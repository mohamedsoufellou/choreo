package studio

import (
	"os"
	"testing"
)

func TestAgentMaxIterationsDefault(t *testing.T) {
	os.Unsetenv("CHOREO_AGENT_MAX_ITERATIONS")
	if got := agentMaxIterations(); got != defaultAgentMaxIterations {
		t.Fatalf("default=%d got=%d", defaultAgentMaxIterations, got)
	}
}

func TestAgentMaxIterationsEnv(t *testing.T) {
	t.Setenv("CHOREO_AGENT_MAX_ITERATIONS", "128")
	if got := agentMaxIterations(); got != 128 {
		t.Fatalf("expected 128, got %d", got)
	}
}

func TestAgentMaxIterationsEnvCapped(t *testing.T) {
	t.Setenv("CHOREO_AGENT_MAX_ITERATIONS", "9999")
	if got := agentMaxIterations(); got != agentMaxIterationsCap {
		t.Fatalf("expected cap %d, got %d", agentMaxIterationsCap, got)
	}
}
