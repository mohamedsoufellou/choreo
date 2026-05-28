import type { AgentLLMUsageStep, AgentLLMUsageTotals } from "@/shared/types";

type Listener = () => void;

const emptyTotals = (): AgentLLMUsageTotals => ({
  inputTokens: 0,
  outputTokens: 0,
  cacheReadInputTokens: 0,
  cacheCreationInputTokens: 0,
  estimatedCostUsd: 0,
  requestCount: 0,
});

let liveSteps: AgentLLMUsageStep[] = [];
let liveTotals: AgentLLMUsageTotals = emptyTotals();
let agentStreaming = false;
const listeners = new Set<Listener>();

function notify() {
  listeners.forEach((fn) => fn());
}

export function resetLiveAgentUsage() {
  liveSteps = [];
  liveTotals = emptyTotals();
  notify();
}

export function applyLiveAgentUsage(step: AgentLLMUsageStep, sessionTotals: AgentLLMUsageTotals) {
  liveSteps = [...liveSteps, step];
  liveTotals = sessionTotals;
  notify();
}

export function setAgentStreaming(active: boolean) {
  agentStreaming = active;
  notify();
}

export function isAgentStreaming() {
  return agentStreaming;
}

export function subscribeLiveAgentUsage(listener: Listener) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function getLiveAgentUsage() {
  return { steps: liveSteps, totals: liveTotals };
}

export function formatTokens(n: number): string {
  return n.toLocaleString();
}

export function formatUsd(n: number): string {
  if (n === 0) return "$0.00";
  if (n < 0.01) return `$${n.toFixed(6)}`;
  return `$${n.toFixed(4)}`;
}

export function formatTime(iso?: string): string {
  if (!iso) return "—";
  try {
    return new Date(iso).toLocaleString();
  } catch {
    return iso;
  }
}

export function formatDuration(ms?: number): string {
  if (!ms || ms <= 0) return "—";
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}
