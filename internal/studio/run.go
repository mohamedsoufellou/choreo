package studio

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/executor"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
	"github.com/mohamedsoufellou/choreo/pkg/report"
)

func (s *Server) runFlow(flowPath string, startStepIndex int) (string, error) {
	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		return "", fmt.Errorf("no device attached")
	}

	flowPath = strings.TrimSpace(flowPath)
	if flowPath == "" {
		return "", fmt.Errorf("flow path is required")
	}

	parsed, err := flow.ParseFile(flowPath)
	if err != nil {
		return "", err
	}

	if startStepIndex < 0 {
		startStepIndex = 0
	}
	if startStepIndex >= len(parsed.Steps) {
		return "", fmt.Errorf("startStepIndex %d out of range (flow has %d steps)", startStepIndex, len(parsed.Steps))
	}

	s.runMu.Lock()
	if s.runCancel != nil {
		s.runMu.Unlock()
		return "", fmt.Errorf("a flow is already running")
	}
	runID := fmt.Sprintf("run-%d", time.Now().UnixNano())
	ctx, cancel := context.WithCancel(context.Background())
	s.runCancel = cancel
	s.runMu.Unlock()

	go func() {
		defer func() {
			s.runMu.Lock()
			s.runCancel = nil
			s.runMu.Unlock()
			cancel()
		}()

		cfg := s.session.configSnapshot()
		if cfg == nil {
			s.session.emit(Event{Type: "error", Message: "missing studio config"})
			return
		}

		outputDir := filepath.Join(s.opts.RootDir, "reports", time.Now().Format("2006-01-02_15-04-05"))
		deviceInfo := deviceReport(cfg, driver)
		driverName := resolveDriver(cfg)

		runner := executor.New(driver, executor.RunnerConfig{
			OutputDir:          outputDir,
			Artifacts:          executor.ArtifactOnFailure,
			Device:             deviceInfo,
			App:                appReport(cfg, driver),
			RunnerVersion:      cfg.RunnerVersion,
			DriverName:         driverName,
			Env:                cfg.Env,
			WaitForIdleTimeout: cfg.WaitForIdleTimeout,
			TypingFrequency:    cfg.TypingFrequency,
			DeviceInfo:         &deviceInfo,
			StartStepIndex:     startStepIndex,
			OnFlowStart: func(flowIdx, totalFlows int, name, file string) {
				s.session.emit(Event{
					Type:       "flow",
					Message:    "flow_start",
					Flow:       name,
					FlowFile:   file,
					RunID:      runID,
					FlowIndex:  flowIdx,
					TotalFlows: totalFlows,
				})
			},
			OnStepComplete: func(idx int, desc string, passed bool, durationMs int64, errMsg string) {
				s.session.emit(Event{
					Type:       "step",
					StepIndex:  idx,
					StepDesc:   desc,
					Passed:     passed,
					DurationMs: durationMs,
					Error:      errMsg,
					RunID:      runID,
					FlowFile:   flowPath,
				})
			},
			OnNestedStep: func(depth int, desc string, passed bool, durationMs int64, errMsg string) {
				s.session.emit(Event{
					Type:       "step",
					Depth:      depth,
					StepDesc:   desc,
					Passed:     passed,
					DurationMs: durationMs,
					Error:      errMsg,
					RunID:      runID,
				})
			},
			OnNestedFlowStart: func(depth int, desc string) {
				s.session.emit(Event{
					Type:    "log",
					Message: desc,
					Depth:   depth,
					RunID:   runID,
				})
			},
			OnFlowEnd: func(name string, passed bool, durationMs int64, errMsg string) {
				s.session.emit(Event{
					Type:       "flow",
					Message:    "flow_end",
					Flow:       name,
					Passed:     passed,
					DurationMs: durationMs,
					Error:      errMsg,
					RunID:      runID,
				})
			},
		})

		s.session.emit(Event{
			Type:           "run_start",
			Message:        "run started",
			FlowFile:       flowPath,
			RunID:          runID,
			StartStepIndex: startStepIndex,
			TotalSteps:     len(parsed.Steps),
		})

		result, runErr := runner.Run(ctx, []flow.Flow{*parsed})
		reportURL := "/reports/" + filepath.Base(outputDir) + "/index.html"
		reportPath := filepath.Join(outputDir, "index.html")

		status := report.StatusPassed
		if runErr != nil {
			s.session.emit(Event{Type: "error", Message: runErr.Error(), RunID: runID})
		}
		if result != nil && result.Status == report.StatusFailed {
			status = report.StatusFailed
		}

		s.session.emit(Event{
			Type:       "report",
			Message:    string(status),
			ReportPath: reportPath,
			ReportURL:  reportURL,
			RunID:      runID,
			Passed:     status == report.StatusPassed,
		})
		s.session.emit(Event{
			Type:    "run_end",
			RunID:   runID,
			Passed:  status == report.StatusPassed,
			Message: "run complete",
		})
	}()

	return runID, nil
}

func (s *Server) stopRun() {
	s.runMu.Lock()
	cancel := s.runCancel
	s.runMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func deviceReport(cfg *StudioConfig, driver core.Driver) report.Device {
	if cfg != nil && cfg.DeviceReport != nil {
		return cfg.DeviceReport(driver)
	}
	pi := driver.GetPlatformInfo()
	if pi == nil {
		return report.Device{}
	}
	return report.Device{
		ID:          pi.DeviceID,
		Platform:    pi.Platform,
		Name:        pi.DeviceName,
		OSVersion:   pi.OSVersion,
		IsSimulator: pi.IsSimulator,
	}
}

func appReport(cfg *StudioConfig, driver core.Driver) report.App {
	if cfg != nil && cfg.AppReport != nil {
		return cfg.AppReport(driver)
	}
	pi := driver.GetPlatformInfo()
	if pi == nil {
		return report.App{}
	}
	return report.App{ID: pi.AppID, Version: pi.AppVersion}
}

func resolveDriver(cfg *StudioConfig) string {
	if cfg != nil && cfg.ResolveDriver != nil {
		return cfg.ResolveDriver(cfg)
	}
	return cfg.Driver
}
