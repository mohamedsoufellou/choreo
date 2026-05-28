package studio

import (
	"testing"
)

func TestEstimateLLMCostUSD(t *testing.T) {
	cost := estimateLLMCostUSD("deepseek/deepseek-v4-flash", anthropicUsage{
		InputTokens:  1_000_000,
		OutputTokens: 500_000,
	})
	if cost < 0.2 || cost > 0.25 {
		t.Fatalf("expected ~0.22 cost, got %v", cost)
	}
}

func TestEstimateLLMCostFreeModel(t *testing.T) {
	cost := estimateLLMCostUSD("deepseek/deepseek-v4-flash:free", anthropicUsage{
		InputTokens:  100_000,
		OutputTokens: 100_000,
	})
	if cost != 0 {
		t.Fatalf("expected free model cost 0, got %v", cost)
	}
}

func TestSumUsageSteps(t *testing.T) {
	totals := sumUsageSteps([]AgentLLMUsageStep{
		{InputTokens: 100, OutputTokens: 50, EstimatedCostUSD: 0.001},
		{InputTokens: 200, OutputTokens: 25, EstimatedCostUSD: 0.002},
	})
	if totals.InputTokens != 300 || totals.OutputTokens != 75 || totals.RequestCount != 2 {
		t.Fatalf("unexpected totals: %+v", totals)
	}
	if totals.EstimatedCostUSD != 0.003 {
		t.Fatalf("cost=%v", totals.EstimatedCostUSD)
	}
}
