package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func uxToolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "observe_screen",
			"description": "Capture current screen state and update app map. Returns elements and tap suggestions.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"force": map[string]any{"type": "boolean"},
				},
			},
		},
		{
			"name":        "perform_step",
			"description": "Execute one Maestro step on device (tap, scroll, back, inputText, etc.).",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"yaml": map[string]any{"type": "string", "description": "Single step YAML with leading -"},
				},
				"required": []string{"yaml"},
			},
		},
		{
			"name":         "get_app_map",
			"description":  "Load cached app discovery map: screens, nav, paths.",
			"input_schema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":         "get_app_profile",
			"description":  "Load app semantic brief and constraints.",
			"input_schema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":         "get_device_context",
			"description":  "Device and foreground app info.",
			"input_schema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":         "get_ui_tree",
			"description":  "Compact UI hierarchy summary.",
			"input_schema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "ask_user",
			"description": "Pause and ask the human for help. Use for login (manual_action), choices, or confirmation.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind": map[string]any{
						"type":        "string",
						"enum":        []string{"manual_action", "choice", "freeform", "confirm"},
						"description": "manual_action=user acts on device; choice=pick option; freeform=text; confirm=continue/abort",
					},
					"question": map[string]any{"type": "string"},
					"choices": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"id":    map[string]any{"type": "string"},
								"label": map[string]any{"type": "string"},
							},
						},
					},
				},
				"required": []string{"kind", "question"},
			},
		},
		{
			"name":        "record_finding",
			"description": "Record a UX finding (issue or positive note).",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"severity":    map[string]any{"type": "string", "enum": []string{"blocker", "major", "minor", "positive"}},
					"category":    map[string]any{"type": "string", "description": "e.g. dead_end, missing_label, login_wall, stuck, confusion"},
					"screen":      map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
				},
				"required": []string{"severity", "category", "description"},
			},
		},
		{
			"name":        "finish_exploration",
			"description": "End exploration and generate the UX report with scores.",
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"reason": map[string]any{"type": "string"},
				},
			},
		},
	}
}

func uxToolDefinitionsOpenAI() []map[string]any {
	tools := uxToolDefinitions()
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		fn := map[string]any{
			"name":        tool["name"],
			"description": tool["description"],
		}
		if schema, ok := tool["input_schema"]; ok {
			fn["parameters"] = schema
		}
		out = append(out, map[string]any{"type": "function", "function": fn})
	}
	return out
}

type uxToolFinish struct {
	done   bool
	report *UxReport
}

func (s *Server) executeUxTool(ctx context.Context, name string, input json.RawMessage, session *uxSessionState, actx AgentContext, emit *agentEmitter, provider, model, apiKey string, r *http.Request) (agentToolOutcome, *uxToolFinish) {
	var inputObj any
	if len(input) > 0 {
		_ = json.Unmarshal(input, &inputObj)
	}
	if inputObj == nil {
		inputObj = map[string]any{}
	}
	emit.send(map[string]any{"type": "tool_start", "name": name, "input": inputObj})
	if msg := uxToolStatusMessage(name, inputObj); msg != "" {
		emit.send(map[string]any{"type": "status", "phase": "tools", "message": msg})
	}

	var result any
	var images []agentImageBlock
	var err error
	var finish *uxToolFinish

	switch name {
	case "observe_screen":
		emitAgentIntent(emit, "reading", "observe", "", s.journalLastScreenKey(), 0, 0)
		result, images, err = s.toolObserveScreen(input, actx)
		if err == nil {
			if m, ok := result.(map[string]any); ok {
				sk, _ := m["screen"].(string)
				if sk != "" {
					session.noteScreen(sk)
				}
				fp, _ := m["fingerprint"].(string)
				if fp != "" {
					session.noteFingerprint(fp)
				}
				s.runUxCritic(session, m, sk, fp, false, "", emit, actx)
				status := s.attachUxPlanner(m, session, actx, sk)
				emitPlannerStatus(emit, status)
			}
			s.emitUxScreenTips(emit, result)
			s.emitUxScores(session, actx, emit)
		}
	case "perform_step":
		// Capture intent BEFORE running the step so the critic can verify it.
		stepYAML := uxToolInputYAML(input)
		intent, target := classifyStepIntent(stepYAML)
		session.rememberActionIntent(intent, target)
		preScreen := s.journalLastScreenKey()
		ix, iy := 0, 0
		intent, target, ix, iy = s.resolveStepTargetCoords(actx, preScreen, stepYAML)
		emitAgentIntent(emit, "perform_step", intent, target, preScreen, ix, iy)

		preFP, _ := session.snapshotFingerprint()

		result, err = s.toolPerformStep(input, emit, actx)
		if err == nil {
			if m, ok := result.(map[string]any); ok {
				failed := false
				stepErrMsg := ""
				if stuck, _ := m["stuck"].(bool); stuck {
					session.noteStuck()
					failed = true
				}
				if errMsg, hasErr := m["error"].(string); hasErr && errMsg != "" {
					failed = true
					stepErrMsg = errMsg
				}
				if succ, hasSucc := m["success"].(bool); hasSucc && !succ {
					failed = true
				}
				action := s.journalLastAction()
				session.noteStep(action, failed)

				postScreen := s.journalLastScreenKey()
				progressed := postScreen != "" && postScreen != preScreen
				session.bumpNoNewScreenStreak(progressed)

				if postScreen != "" {
					session.noteScreen(postScreen)
				}

				// Verify what the model intended actually happened.
				postFP, currentElements := s.captureCurrentFingerprintAndElements(actx)
				if postFP != "" {
					session.noteFingerprint(postFP)
				}
				m["verification"] = buildVerification(intent, target, preFP, postFP, preScreen, postScreen, failed, stepErrMsg)
				if postFP != "" {
					m["fingerprint"] = postFP
				}
				s.runUxCritic(session, m, postScreen, postFP, failed, stepErrMsg, emit, actx)
				status := s.attachUxPlannerWithElements(m, session, actx, postScreen, currentElements)
				emitPlannerStatus(emit, status)
				s.emitUxPerformTips(emit, result)
			}
			desc := friendlyStepDescription(stepYAML)
			emitStepRecorded(emit, s.journalLastAction(), desc, ix, iy)
			s.emitUxScores(session, actx, emit)
		}
	case "get_app_map":
		result, err = s.toolGetAppMap(actx)
	case "get_app_profile":
		result, err = s.toolGetAppProfile(actx)
	case "get_device_context":
		result, err = s.toolGetDeviceContext(actx)
	case "get_ui_tree":
		result, err = s.toolGetUITree()
	case "ask_user":
		result, err = s.toolUxAskUser(ctx, input, session, emit)
	case "record_finding":
		result, err = s.toolUxRecordFinding(input, session, actx, emit)
	case "finish_exploration":
		result, finish, err = s.toolUxFinishExploration(r, session, actx, emit, provider, model, apiKey, input)
	default:
		err = fmt.Errorf("unknown tool: %s", name)
	}

	if err != nil {
		result = map[string]string{"error": err.Error()}
	}
	emit.send(map[string]any{"type": "tool_result", "name": name, "result": result})
	return agentToolOutcome{Result: result, Images: images}, finish
}

func (s *Server) toolUxAskUser(ctx context.Context, input json.RawMessage, session *uxSessionState, emit *agentEmitter) (any, error) {
	var args struct {
		Kind     string `json:"kind"`
		Question string `json:"question"`
		Choices  []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, err
	}
	kind := normalizeUxAskKind(args.Kind)
	question := strings.TrimSpace(args.Question)
	if question == "" {
		return nil, fmt.Errorf("question is required")
	}

	askID := fmt.Sprintf("ux-ask-%d", time.Now().UnixNano())
	choices := make([]map[string]string, 0, len(args.Choices))
	for _, c := range args.Choices {
		choices = append(choices, map[string]string{"id": c.ID, "label": c.Label})
	}

	emit.send(map[string]any{
		"type":     "confirm_ask",
		"id":       askID,
		"kind":     kind,
		"question": question,
		"choices":  choices,
	})

	ans, err := s.waitForUxAsk(ctx, askID, emit)
	if err != nil {
		return nil, err
	}

	var answerText string
	switch kind {
	case "confirm":
		if !ans.Approved {
			answerText = "aborted"
			session.recordHelp(kind, question, answerText)
			return map[string]any{"status": "aborted", "approved": false}, nil
		}
		answerText = "approved"
	case "choice":
		answerText = ans.ChoiceID
		if answerText == "" {
			answerText = ans.Text
		}
	case "freeform":
		answerText = ans.Text
	default:
		if ans.Approved || ans.Text == "" {
			answerText = "done"
		} else {
			answerText = ans.Text
		}
	}
	session.recordHelp(kind, question, answerText)

	return map[string]any{
		"status":   "answered",
		"kind":     kind,
		"approved": ans.Approved,
		"choiceId": ans.ChoiceID,
		"text":     ans.Text,
		"answer":   answerText,
	}, nil
}

func (s *Server) toolUxRecordFinding(input json.RawMessage, session *uxSessionState, actx AgentContext, emit *agentEmitter) (any, error) {
	var args struct {
		Severity    string `json:"severity"`
		Category    string `json:"category"`
		Screen      string `json:"screen"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Description) == "" {
		return nil, fmt.Errorf("description is required")
	}
	severity := UxFindingSeverity(strings.TrimSpace(args.Severity))
	if severity == "" {
		severity = UxSeverityMinor
	}
	screen := strings.TrimSpace(args.Screen)
	if screen == "" {
		screen = s.journalLastScreenKey()
	}
	stepIdx := len(session.findings)
	f := session.recordFinding(severity, strings.TrimSpace(args.Category), screen, strings.TrimSpace(args.Description), stepIdx)

	emit.send(map[string]any{
		"type":    "finding_recorded",
		"finding": f,
	})
	s.persistUxCheckpoint(session, actx)
	return map[string]any{"recorded": true, "finding": f}, nil
}

func (s *Server) toolUxFinishExploration(r *http.Request, session *uxSessionState, actx AgentContext, emit *agentEmitter, provider, model, apiKey string, input json.RawMessage) (any, *uxToolFinish, error) {
	var args struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(input, &args)

	knownScreens := 0
	if m, _, err := s.loadAppMapForContext(actx); err == nil && m != nil {
		knownScreens = len(m.Screens)
	}

	scores := computeUxScores(session, knownScreens)
	session.setScores(scores)

	report := session.buildFinalReport(s.opts.RootDir, "")
	report.Scores = scores

	summary, clarity := s.generateUxLLMSummary(r, provider, model, apiKey, report)
	if clarity > 0 {
		scores.Clarity = clarity
		scores.Overall = (scores.Coverage + scores.Stability + scores.Friction + clarity) / 4
		report.Scores = scores
		session.setScores(scores)
	}
	if summary != "" {
		report.Summary = summary
	} else if args.Reason != "" {
		report.Summary = args.Reason
	}
	session.setFinished(report.Summary)

	path, err := saveUxReport(s.opts.RootDir, report)
	if err != nil {
		return nil, nil, err
	}
	htmlPath, _ := saveUxReportHTML(s.opts.RootDir, report)

	emit.send(map[string]any{
		"type":    "ux_report",
		"report":  report,
		"file":    path,
		"htmlUrl": "/ux-reports/" + session.sessionID + ".html",
	})
	if htmlPath != "" {
		_ = htmlPath
	}

	return map[string]any{
		"status":    "finished",
		"sessionId": report.SessionID,
		"scores":    report.Scores,
		"summary":   report.Summary,
		"file":      path,
	}, &uxToolFinish{done: true, report: report}, nil
}

func (s *Server) emitUxScores(session *uxSessionState, actx AgentContext, emit *agentEmitter) {
	knownScreens := 0
	if m, _, err := s.loadAppMapForContext(actx); err == nil && m != nil {
		knownScreens = len(m.Screens)
	}
	scores := computeUxScores(session, knownScreens)
	session.setScores(scores)
	emit.send(map[string]any{"type": "ux_score", "scores": scores})
	s.persistUxCheckpoint(session, actx)
}

func (s *Server) generateUxLLMSummary(r *http.Request, provider, model, apiKey string, report *UxReport) (string, int) {
	prompt := buildUxSummaryPrompt(report)
	if strings.TrimSpace(apiKey) == "" {
		return fallbackUxSummary(report), 0
	}

	body := openAIRequestBody{
		Model:     model,
		MaxTokens: 512,
		Messages: []openAIMessage{
			{Role: "system", Content: "You are a UX auditor. Respond with JSON only."},
			{Role: "user", Content: prompt},
		},
		Stream: false,
	}

	if provider == providerOpenRouter {
		state, err := callOpenRouterChatBuffered(r, apiKey, body, nil)
		if err != nil || state == nil {
			return fallbackUxSummary(report), 0
		}
		text := extractTextFromStreamState(state)
		summary, clarity := parseUxSummaryResponse(text)
		if clarity == 0 {
			clarity = report.Scores.Clarity
		}
		if summary == "" {
			summary = fallbackUxSummary(report)
		}
		return summary, clarity
	}

	// Anthropic fallback via simple HTTP
	text, err := s.callAnthropicText(r, apiKey, model, prompt)
	if err != nil {
		return fallbackUxSummary(report), 0
	}
	summary, clarity := parseUxSummaryResponse(text)
	if clarity == 0 {
		clarity = report.Scores.Clarity
	}
	return summary, clarity
}

func fallbackUxSummary(report *UxReport) string {
	return fmt.Sprintf(
		"Explored %d screens in %d steps with %d findings (%d blockers). Overall score: %d/100.",
		report.Metrics.ScreensVisited,
		report.Metrics.StepsTaken,
		len(report.Findings),
		countSeverity(report.Findings, UxSeverityBlocker),
		report.Scores.Overall,
	)
}

func countSeverity(findings []UxFinding, sev UxFindingSeverity) int {
	n := 0
	for _, f := range findings {
		if f.Severity == sev {
			n++
		}
	}
	return n
}

func extractTextFromStreamState(state *streamState) string {
	var parts []string
	for _, b := range state.blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func (s *Server) callAnthropicText(r *http.Request, apiKey, model, prompt string) (string, error) {
	body, err := json.Marshal(anthropicRequestBody{
		Model:     model,
		MaxTokens: 512,
		System:    "You are a UX auditor. Respond with JSON only.",
		Messages:  []anthropicMessage{{Role: "user", Content: prompt}},
		Stream:    false,
	})
	if err != nil {
		return "", err
	}
	respBody, err := anthropicHTTPPost(r, apiKey, body)
	if err != nil {
		return "", err
	}
	state, err := parseAnthropicMessage(respBody, nil)
	if err != nil {
		return "", err
	}
	return extractTextFromStreamState(state), nil
}

func (s *Server) executeUxToolBlocks(r *http.Request, session *uxSessionState, actx AgentContext, emit *agentEmitter, blocks []contentBlock, visionEnabled bool, provider, model, apiKey string) (bool, []map[string]any, error) {
	toolCount := 0
	for _, block := range blocks {
		if block.Type == "tool_use" {
			toolCount++
		}
	}
	if toolCount == 0 {
		return false, nil, nil
	}

	emit.send(map[string]any{
		"type":    "status",
		"phase":   "tools",
		"message": fmt.Sprintf("Running %d action(s)…", toolCount),
	})

	var toolResults []map[string]any
	finished := false
	for _, block := range blocks {
		if block.Type != "tool_use" {
			continue
		}
		outcome, fin := s.executeUxTool(r.Context(), block.Name, block.Input, session, actx, emit, provider, model, apiKey, r)
		if fin != nil && fin.done {
			finished = true
		}
		toolResults = append(toolResults, buildToolResultMessageWithVision(block.ID, block.Name, outcome, visionEnabled))
	}
	return finished, toolResults, nil
}
