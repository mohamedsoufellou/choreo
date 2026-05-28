package devicectl

import (
	"fmt"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

// ActionRequest describes a shorthand device action.
type ActionRequest struct {
	Action     string  `json:"action"`
	AppID      string  `json:"appId,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	Text       string  `json:"text,omitempty"`
	ClearState bool    `json:"clearState,omitempty"`
	StartX     float64 `json:"startX,omitempty"`
	StartY     float64 `json:"startY,omitempty"`
	EndX       float64 `json:"endX,omitempty"`
	EndY       float64 `json:"endY,omitempty"`
}

// StepForAction maps a shorthand action to a Maestro flow step.
func StepForAction(req ActionRequest) (flow.Step, error) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "home":
		return &flow.PressKeyStep{
			BaseStep: flow.BaseStep{StepType: flow.StepPressKey},
			Key:      "home",
		}, nil
	case "back":
		return &flow.BackStep{BaseStep: flow.BaseStep{StepType: flow.StepBack}}, nil
	case "hidekeyboard", "hide_keyboard":
		return &flow.HideKeyboardStep{BaseStep: flow.BaseStep{StepType: flow.StepHideKeyboard}}, nil
	case "swipe":
		dir := strings.ToUpper(strings.TrimSpace(req.Direction))
		if dir == "" {
			dir = "UP"
		}
		return &flow.SwipeStep{
			BaseStep:  flow.BaseStep{StepType: flow.StepSwipe},
			Direction: dir,
		}, nil
	case "swipe_coords":
		return &flow.SwipeStep{
			BaseStep: flow.BaseStep{StepType: flow.StepSwipe},
			StartX:   int(req.StartX + 0.5),
			StartY:   int(req.StartY + 0.5),
			EndX:     int(req.EndX + 0.5),
			EndY:     int(req.EndY + 0.5),
		}, nil
	case "launch", "launchapp":
		return &flow.LaunchAppStep{
			BaseStep:   flow.BaseStep{StepType: flow.StepLaunchApp},
			AppID:      strings.TrimSpace(req.AppID),
			ClearState: req.ClearState,
		}, nil
	case "stop", "stopapp":
		return &flow.StopAppStep{
			BaseStep: flow.BaseStep{StepType: flow.StepStopApp},
			AppID:    strings.TrimSpace(req.AppID),
		}, nil
	case "kill", "killapp":
		return &flow.KillAppStep{
			BaseStep: flow.BaseStep{StepType: flow.StepKillApp},
			AppID:    strings.TrimSpace(req.AppID),
		}, nil
	case "wipe", "clearstate", "clear_state":
		appID := strings.TrimSpace(req.AppID)
		if appID == "" {
			return nil, fmt.Errorf("appId is required for wipe")
		}
		return &flow.ClearStateStep{
			BaseStep: flow.BaseStep{StepType: flow.StepClearState},
			AppID:    appID,
		}, nil
	case "type", "inputtext", "input_text":
		text := req.Text
		if text == "" {
			return nil, fmt.Errorf("text is required")
		}
		return &flow.InputTextStep{
			BaseStep: flow.BaseStep{StepType: flow.StepInputText},
			Text:     text,
		}, nil
	default:
		return nil, fmt.Errorf("unknown action: %s", req.Action)
	}
}

// ScaleSwipeCoords scales swipe coordinate actions using the driver screen geometry.
func ScaleSwipeCoords(driver core.Driver, req *ActionRequest) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != "swipe_coords" {
		return
	}
	x1, y1 := ScaleTapCoordinates(driver, req.StartX, req.StartY)
	x2, y2 := ScaleTapCoordinates(driver, req.EndX, req.EndY)
	req.StartX = float64(x1)
	req.StartY = float64(y1)
	req.EndX = float64(x2)
	req.EndY = float64(y2)
}
