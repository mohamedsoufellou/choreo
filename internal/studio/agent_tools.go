package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func agentToolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "submit_flow_spec",
			"description": "Create a new flow from minimal JSON (preferred). Pass name and optional appId. By default useRecordedSteps is true — steps come from exploration journal (get_recorded_steps); only pass steps when useRecordedSteps is false.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":      map[string]any{"type": "string", "description": "Flow name without extension, e.g. smoke-test"},
					"appId":     map[string]any{"type": "string", "description": "Bundle ID / package name for flow header"},
					"launchApp": map[string]any{"type": "boolean", "description": "If true, prepend - launchApp step (ignored when useRecordedSteps is true and journal already contains launchApp)"},
					"useRecordedSteps": map[string]any{
						"type":        "boolean",
						"description": "When true (default), build steps from get_recorded_steps journal only — do not invent steps",
					},
					"steps": map[string]any{
						"type":        "array",
						"description": "Only when useRecordedSteps is false: Maestro step YAML fragments",
						"items":       map[string]any{},
					},
				},
				"required": []string{"name"},
			},
		},
		{
			"name":        "create_flow",
			"description": "Create a new flow file. REQUIRED: name (e.g. ration-smoke-test) and content (full YAML). Saved as flows/{name}.yaml and appears in the sidebar immediately. Use this for all new flows.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":    map[string]any{"type": "string", "description": "Flow name without extension, e.g. ration-smoke-test"},
					"content": map[string]any{"type": "string", "description": "Full Maestro YAML content"},
				},
				"required": []string{"name", "content"},
			},
		},
		{
			"name":        "list_flows",
			"description": "List all valid Maestro flow YAML files in the workspace.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "read_flow",
			"description": "Read a flow YAML file. Only when the user named the file or you are editing a flow they referenced — do not read unrelated flows for context.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "Absolute or workspace-relative path to the .yaml file"},
				},
				"required": []string{"path"},
			},
		},
		{
			"name":        "write_flow",
			"description": "Update an existing flow or create at a specific path. REQUIRED: path (e.g. flows/smoke-test.yaml) AND content. For new flows prefer create_flow.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":    map[string]any{"type": "string", "description": "Required path, e.g. flows/smoke-test.yaml"},
					"content": map[string]any{"type": "string", "description": "Required full YAML content"},
					"create":  map[string]any{"type": "boolean", "description": "If true, fail when the file already exists"},
				},
				"required": []string{"path", "content"},
			},
		},
		{
			"name":        "validate_flow",
			"description": "Validate Maestro YAML content without saving to disk.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"content": map[string]any{"type": "string", "description": "YAML content to validate"},
				},
				"required": []string{"content"},
			},
		},
		{
			"name":        "get_app_profile",
			"description": "Load the app semantic brief (.choreo/apps/{appId}.profile.yaml): description, capabilities, constraints, known flows. Includes auto discovery snapshot from app map when no manual profile exists.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "get_app_map",
			"description": "Load the cached app discovery map (.choreo/apps/{appId}.yaml): known screens, elements, navigation, and proven paths. Call FIRST before exploring — avoids re-discovering known UI and saves tokens.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "observe_screen",
			"description": "Capture screen state. Returns cached compact data when the screen is already in the app map (no screenshot, saves tokens). Set force=true for a fresh screenshot. Updates .choreo/apps/ automatically.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"force": map[string]any{"type": "boolean", "description": "If true, always capture screenshot even when screen is cached"},
				},
			},
		},
		{
			"name":        "perform_step",
			"description": "Execute exactly one Maestro step on the attached device (exploration). Input yaml must be a single step, e.g. - tapOn: \"Login\" or - inputText: \"hello\". Runs automatically without user confirmation.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"yaml": map[string]any{"type": "string", "description": "Single Maestro step YAML (with leading -)"},
				},
				"required": []string{"yaml"},
			},
		},
		{
			"name":        "get_recorded_steps",
			"description": "Return steps performed on device during this session, plus last screen/action and user task. Call before submit_flow_spec to verify the journey matches the user's requested end state.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "get_device_context",
			"description": "Get attached device info, app state, and target appId from Studio.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "get_ui_tree",
			"description": "Get a compact summary of the current on-screen UI hierarchy. Requires an attached device.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "run_flow",
			"description": "Request to run a flow on the attached device. The user must confirm in the UI before execution.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"flow":    map[string]any{"type": "string", "description": "Path to the flow YAML file"},
					"summary": map[string]any{"type": "string", "description": "Brief description shown to the user in the confirmation prompt"},
				},
				"required": []string{"flow"},
			},
		},
		{
			"name":        "stop_run",
			"description": "Stop the currently running flow.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (s *Server) executeAgentTool(ctx context.Context, name string, input json.RawMessage, actx AgentContext, emit *agentEmitter) agentToolOutcome {
	var inputObj any
	if len(input) > 0 {
		_ = json.Unmarshal(input, &inputObj)
	}
	if inputObj == nil {
		inputObj = map[string]any{}
	}
	emit.send(map[string]any{
		"type":  "tool_start",
		"name":  name,
		"input": inputObj,
	})

	var result any
	var images []agentImageBlock
	var err error

	switch name {
	case "list_flows":
		result, err = s.toolListFlows()
	case "read_flow":
		result, err = s.toolReadFlow(input)
	case "write_flow":
		result, err = s.toolWriteFlow(input, emit)
	case "create_flow":
		result, err = s.toolCreateFlow(input, emit, actx)
	case "submit_flow_spec":
		result, err = s.toolSubmitFlowSpec(input, emit, actx)
	case "validate_flow":
		result, err = s.toolValidateFlow(input)
	case "observe_screen":
		result, images, err = s.toolObserveScreen(input, actx)
	case "perform_step":
		result, err = s.toolPerformStep(input, emit, actx)
	case "get_recorded_steps":
		result, err = s.toolGetRecordedSteps(actx)
	case "get_app_profile":
		result, err = s.toolGetAppProfile(actx)
	case "get_app_map":
		result, err = s.toolGetAppMap(actx)
	case "get_device_context":
		result, err = s.toolGetDeviceContext(actx)
	case "get_ui_tree":
		result, err = s.toolGetUITree()
	case "run_flow":
		result, err = s.toolRunFlow(ctx, input, emit)
	case "stop_run":
		result, err = s.toolStopRun()
	default:
		err = fmt.Errorf("unknown tool: %s", name)
	}

	if err != nil {
		result = map[string]string{"error": err.Error()}
	}

	emit.send(map[string]any{
		"type":   "tool_result",
		"name":   name,
		"result": result,
	})
	return agentToolOutcome{Result: result, Images: images}
}

func (s *Server) toolListFlows() (any, error) {
	resp, err := listFlows(s.opts.RootDir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(resp.Flows))
	for i, f := range resp.Flows {
		paths[i] = f.Path
	}
	return map[string]any{"flows": paths, "count": len(paths)}, nil
}

func (s *Server) toolReadFlow(input json.RawMessage) (any, error) {
	var args struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Path) == "" {
		return nil, fmt.Errorf("path is required")
	}
	path := resolveFlowPath(s.opts.RootDir, args.Path)
	if err := s.guardPath(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path) //#nosec G304
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"path":    path,
		"content": string(data),
	}, nil
}

func parseToolInputMap(input json.RawMessage) (map[string]any, error) {
	if len(input) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(input, &m); err != nil {
		return nil, fmt.Errorf("invalid tool input JSON (response may be truncated): %w", err)
	}
	if m == nil {
		return map[string]any{}, nil
	}
	return m, nil
}

func stringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

type writeFlowArgs struct {
	Path    string
	Content string
	Create  bool
}

func parseWriteFlowArgs(input json.RawMessage) (writeFlowArgs, error) {
	m, err := parseToolInputMap(input)
	if err != nil {
		return writeFlowArgs{}, err
	}

	args := writeFlowArgs{
		Path:    stringField(m, "path", "file", "filepath", "flow", "flow_path", "filename"),
		Content: stringField(m, "content", "yaml", "body", "text"),
	}
	if v, ok := m["create"].(bool); ok {
		args.Create = v
	}

	if args.Path == "" && args.Content != "" {
		args.Path = "flows/smoke-test.yaml"
	}
	if name := stringField(m, "name", "flow", "title"); args.Path == "" && name != "" && args.Content != "" {
		args.Path = "flows/" + strings.TrimSuffix(name, ".yaml") + ".yaml"
	}
	if args.Path == "" && args.Content == "" {
		return args, fmt.Errorf("path is required (e.g. flows/smoke-test.yaml)")
	}
	if args.Content == "" {
		return args, fmt.Errorf("content is required")
	}
	return args, nil
}

func (s *Server) toolSubmitFlowSpec(input json.RawMessage, emit *agentEmitter, actx AgentContext) (any, error) {
	spec, err := parseFlowSpec(input)
	if err != nil {
		return nil, err
	}
	if spec.AppID == "" && strings.TrimSpace(actx.AppID) != "" {
		spec.AppID = strings.TrimSpace(actx.AppID)
	}

	useRecorded := spec.UseRecordedSteps == nil || *spec.UseRecordedSteps
	var stepDiff map[string]any

	if useRecorded {
		journal := s.journalSteps()
		if len(journal) == 0 {
			return nil, fmt.Errorf("no recorded exploration steps — walk the journey with perform_step first, or set useRecordedSteps: false and pass steps explicitly")
		}
		if len(spec.Steps) > 0 {
			journalNorm := journalStepsToNormalized(journal)
			modelNorm, normErr := flowSpecStepsToNormalized(spec.Steps)
			if normErr == nil && !specStepsMatchJournal(journalNorm, modelNorm) {
				stepDiff = diffSpecFromJournal(journalNorm, modelNorm)
			}
		}
		recordedSteps, convErr := recordedStepsToFlowSpecSteps(journal)
		if convErr != nil {
			return nil, convErr
		}
		if len(recordedSteps) > agentMaxFlowSpecSteps {
			return nil, fmt.Errorf("too many recorded steps (max %d)", agentMaxFlowSpecSteps)
		}
		spec.Steps = recordedSteps
		if journalContainsLaunchApp(journal) {
			spec.LaunchApp = false
		}
	} else if len(spec.Steps) > agentMaxFlowSpecSteps {
		return nil, fmt.Errorf("too many steps (max %d)", agentMaxFlowSpecSteps)
	}

	content, err := hydrateFlowSpec(spec)
	if err != nil {
		return nil, err
	}
	path := "flows/" + strings.TrimSuffix(spec.Name, ".yaml") + ".yaml"
	out, err := s.saveFlowFile(path, content, false, emit)
	if err != nil {
		return out, err
	}
	if saveErr := s.saveRecordedPathToAppMap(actx, spec.Name); saveErr != nil {
		if m, ok := out.(map[string]any); ok {
			m["appMapWarning"] = saveErr.Error()
		}
	}
	if m, ok := out.(map[string]any); ok {
		m["hydratedFromSpec"] = true
		if useRecorded {
			m["usedRecordedSteps"] = true
			m["recordedStepCount"] = len(spec.Steps)
		}
		if stepDiff != nil {
			m["stepDiffWarning"] = stepDiff
			m["warning"] = "Submitted steps were taken from the exploration journal; model-provided steps differed from recorded steps"
		}
	}
	return out, nil
}

func (s *Server) toolCreateFlow(input json.RawMessage, emit *agentEmitter, actx AgentContext) (any, error) {
	m, err := parseToolInputMap(input)
	if err != nil {
		return nil, err
	}
	name := stringField(m, "name", "flow", "title")
	content := stringField(m, "content", "yaml", "body", "text")
	if name == "" {
		return nil, fmt.Errorf("name is required (e.g. smoke-test)")
	}
	if content == "" {
		return nil, fmt.Errorf("content is required")
	}
	path := "flows/" + strings.TrimSuffix(name, ".yaml") + ".yaml"
	out, err := s.saveFlowFile(path, content, false, emit)
	if err != nil {
		return out, err
	}
	if saveErr := s.saveRecordedPathToAppMap(actx, name); saveErr != nil {
		if m, ok := out.(map[string]any); ok {
			m["appMapWarning"] = saveErr.Error()
		}
	}
	return out, nil
}

func (s *Server) toolWriteFlow(input json.RawMessage, emit *agentEmitter) (any, error) {
	args, err := parseWriteFlowArgs(input)
	if err != nil {
		return nil, err
	}
	return s.saveFlowFile(args.Path, args.Content, args.Create, emit)
}

func (s *Server) saveFlowFile(relPath, content string, createOnly bool, emit *agentEmitter) (any, error) {
	path := resolveFlowPath(s.opts.RootDir, relPath)
	if err := s.guardPath(path); err != nil {
		return nil, err
	}

	_, statErr := os.Stat(path)
	exists := statErr == nil
	if createOnly && exists {
		return nil, fmt.Errorf("file already exists: %s (omit create or set create:false to update)", path)
	}

	vr := validateYAML(content, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil { //#nosec G306
		return nil, err
	}

	emit.send(map[string]any{"type": "file_open", "path": path})
	emit.send(map[string]any{"type": "flow_created", "path": path, "created": !exists})

	return map[string]any{
		"path":    path,
		"valid":   vr.Valid,
		"errors":  vr.Errors,
		"saved":   true,
		"created": !exists,
	}, nil
}

func (s *Server) toolValidateFlow(input json.RawMessage) (any, error) {
	var args struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, err
	}
	vr := validateYAML(args.Content, "")
	return map[string]any{"valid": vr.Valid, "errors": vr.Errors}, nil
}

func (s *Server) toolGetDeviceContext(actx AgentContext) (any, error) {
	driver, info, attached := s.session.driverSnapshot()
	out := map[string]any{
		"attached":    attached,
		"targetAppId": actx.AppID,
	}
	if !attached || driver == nil {
		out["message"] = "No device attached"
		return out, nil
	}
	if info != nil {
		out["platform"] = info.Platform
		out["osVersion"] = info.OSVersion
		out["deviceName"] = info.DeviceName
		out["deviceId"] = info.DeviceID
		out["isSimulator"] = info.IsSimulator
		if fg := detectForegroundAppID(driver); fg != "" {
			out["foregroundAppId"] = fg
		} else if info.AppID != "" {
			out["foregroundAppId"] = info.AppID
		}
	}
	if state := driver.GetState(); state != nil {
		out["appState"] = state.AppState
		out["orientation"] = state.Orientation
		out["keyboardVisible"] = state.KeyboardVisible
		out["currentActivity"] = state.CurrentActivity
		out["currentScreen"] = state.CurrentScreen
		if state.FocusedElement != nil {
			out["focusedElement"] = state.FocusedElement.Text
		}
	}
	return out, nil
}

func (s *Server) toolGetUITree() (any, error) {
	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		return nil, fmt.Errorf("no device attached")
	}
	raw, err := driver.Hierarchy()
	if err != nil {
		return nil, err
	}
	return map[string]any{"tree": compactHierarchy(raw)}, nil
}

func (s *Server) toolRunFlow(ctx context.Context, input json.RawMessage, emit *agentEmitter) (any, error) {
	var args struct {
		Flow    string `json:"flow"`
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, err
	}
	flowPath := resolveFlowPath(s.opts.RootDir, args.Flow)
	if strings.TrimSpace(args.Flow) == "" {
		return nil, fmt.Errorf("flow path is required")
	}
	if err := s.guardPath(flowPath); err != nil {
		return nil, err
	}

	_, _, attached := s.session.driverSnapshot()
	if !attached {
		return nil, fmt.Errorf("no device attached")
	}

	s.runMu.Lock()
	running := s.runCancel != nil
	s.runMu.Unlock()
	if running {
		return nil, fmt.Errorf("a flow is already running")
	}

	confirmID := fmt.Sprintf("confirm-%d", time.Now().UnixNano())
	ch := make(chan bool, 1)
	agentConfirms.Store(confirmID, ch)
	defer agentConfirms.Delete(confirmID)

	summary := strings.TrimSpace(args.Summary)
	if summary == "" {
		summary = fmt.Sprintf("Run flow %s on the attached device?", filepath.Base(flowPath))
	}

	emit.send(map[string]any{
		"type":    "confirm_run",
		"id":      confirmID,
		"flow":    flowPath,
		"summary": summary,
	})
	emit.send(map[string]any{
		"type":    "status",
		"phase":   "confirm",
		"message": fmt.Sprintf("Waiting for you to approve running %s…", filepath.Base(flowPath)),
	})

	select {
	case approved := <-ch:
		if !approved {
			return map[string]any{"status": "cancelled", "message": "User declined to run the flow"}, nil
		}
	case <-time.After(5 * time.Minute):
		return map[string]any{"status": "timeout", "message": "Confirmation timed out"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	runID, err := s.runFlow(flowPath, 0)
	if err != nil {
		return nil, err
	}

	emit.send(map[string]any{
		"type":  "run_started",
		"runId": runID,
		"flow":  flowPath,
	})
	emit.send(map[string]any{
		"type":    "status",
		"phase":   "running",
		"message": fmt.Sprintf("Running %s on device…", filepath.Base(flowPath)),
	})

	return s.waitForRunResult(ctx, runID, emit)
}

func (s *Server) toolStopRun() (any, error) {
	s.stopRun()
	return map[string]any{"status": "stopped"}, nil
}

func (s *Server) waitForRunResult(ctx context.Context, runID string, emit *agentEmitter) (any, error) {
	ch := s.session.subscribe()
	defer s.session.unsubscribe(ch)

	var steps []map[string]any
	passed := false
	var runErr string

	deadline := time.After(10 * time.Minute)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return nil, fmt.Errorf("event stream closed")
			}
			if ev.RunID != "" && ev.RunID != runID {
				continue
			}
			switch ev.Type {
			case "step":
				step := map[string]any{
					"desc":     ev.StepDesc,
					"passed":   ev.Passed,
					"duration": ev.DurationMs,
				}
				if ev.Error != "" {
					step["error"] = ev.Error
				}
				steps = append(steps, step)
				status := ev.StepDesc
				if status == "" {
					status = "step"
				}
				if !ev.Passed {
					status = "Failed: " + status
				}
				emit.send(map[string]any{
					"type":    "status",
					"phase":   "running",
					"message": fmt.Sprintf("Step %d — %s", len(steps), status),
				})
			case "error":
				runErr = ev.Message
				emit.send(map[string]any{
					"type":    "status",
					"phase":   "running",
					"message": "Run error: " + ev.Message,
				})
			case "report":
				passed = ev.Passed
			case "run_end":
				resultStatus := ternary(passed, "passed", "failed")
				emit.send(map[string]any{
					"type":    "status",
					"phase":   "done",
					"message": fmt.Sprintf("Run finished — %s", resultStatus),
				})
				return map[string]any{
					"status":  resultStatus,
					"passed":  passed,
					"runId":   runID,
					"steps":   steps,
					"error":   runErr,
					"message": ev.Message,
				}, nil
			}
		case <-deadline:
			return map[string]any{"status": "timeout", "runId": runID, "steps": steps}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func resolveFlowPath(root, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return path
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".yaml" && ext != ".yml" {
		path += ".yaml"
	}
	return path
}

func resolveWorkspacePath(root, path string) string {
	return resolveFlowPath(root, path)
}

func ternary(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

func toolResultContent(result any) string {
	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error())
	}
	return string(data)
}
