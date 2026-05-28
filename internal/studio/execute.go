package studio

import (
	"github.com/mohamedsoufellou/choreo/internal/devicectl"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

func (s *Server) executeOnDriver(driver core.Driver, step flow.Step) (*core.CommandResult, error) {
	result, err := devicectl.ExecuteStep(driver, step)
	if err != nil {
		return result, err
	}
	s.session.emit(Event{
		Type:    "log",
		Message: result.Message,
	})
	return result, nil
}

func stepForAction(req ActionRequest) (flow.Step, error) {
	return devicectl.StepForAction(devicectl.ActionRequest(req))
}

func scaleSwipeCoords(driver core.Driver, req *ActionRequest) {
	devicectl.ScaleSwipeCoords(driver, (*devicectl.ActionRequest)(req))
}
