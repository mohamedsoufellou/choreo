import type { PlatformInfo } from "./device";
import type { StudioEvent, ValidationError } from "./flows";

export interface AgentMessage {
  role: "user" | "assistant";
  content: string;
}

export interface AgentContext {
  activeFile?: string;
  fileContent?: string;
  validationErrors?: ValidationError[];
  recentEvents?: StudioEvent[];
  flows?: string[];
  platformInfo?: PlatformInfo | null;
  workspaceRoot?: string;
  appId?: string;
  attached?: boolean;
  running?: boolean;
  currentTask?: string;
}

export interface AgentChatRequest {
  messages: AgentMessage[];
  context: AgentContext;
  turbo?: boolean;
}

export type AgentStreamEvent =
  | { type: "text"; text: string }
  | { type: "status"; message: string; phase?: string }
  | { type: "tool_start"; name: string; input?: unknown }
  | { type: "tool_result"; name: string; result?: unknown }
  | { type: "file_open"; path: string }
  | { type: "flow_created"; path: string; created?: boolean }
  | { type: "confirm_run"; id: string; flow: string; summary?: string }
  | { type: "run_started"; runId: string; flow: string }
  | { type: "step_recorded"; yaml: string; desc?: string; x?: number; y?: number }
  | {
      type: "agent_intent";
      phase: string;
      intent?: string;
      target?: string;
      screen?: string;
      x?: number;
      y?: number;
    }
  | {
      type: "llm_usage";
      step: AgentLLMUsageStep;
      sessionTotals: AgentLLMUsageTotals;
      inputTokens?: number;
      outputTokens?: number;
      cacheReadInputTokens?: number;
      cacheCreationInputTokens?: number;
      estimatedCostUsd?: number;
      model?: string;
      provider?: string;
      iteration?: number;
      durationMs?: number;
    }
  | { type: "error"; message: string }
  | { type: "done" };

export interface AgentLLMUsageTotals {
  inputTokens: number;
  outputTokens: number;
  cacheReadInputTokens: number;
  cacheCreationInputTokens: number;
  estimatedCostUsd: number;
  requestCount: number;
}

export interface AgentLLMUsageStep {
  at: string;
  iteration: number;
  model: string;
  provider: string;
  inputTokens: number;
  outputTokens: number;
  cacheReadInputTokens?: number;
  cacheCreationInputTokens?: number;
  estimatedCostUsd: number;
  reportedCostUsd?: number;
  durationMs?: number;
}

export interface AgentLLMUsageSession {
  id: string;
  startedAt: string;
  endedAt?: string;
  provider: string;
  model: string;
  steps: AgentLLMUsageStep[];
  totals: AgentLLMUsageTotals;
}

export interface AgentUsageResponse {
  current?: AgentLLMUsageSession;
  history: AgentLLMUsageSession[];
  allTime: AgentLLMUsageTotals;
}

export interface AgentToolActivity {
  name: string;
  status: "running" | "done" | "error";
  input?: unknown;
  result?: unknown;
}

export interface AgentPendingConfirm {
  id: string;
  flow: string;
  summary?: string;
}

export interface AgentRecordedStep {
  yaml: string;
  desc?: string;
}

export interface AgentChatMessage {
  role: "user" | "assistant";
  content: string;
  tools?: AgentToolActivity[];
  fileActions?: string[];
  recordedSteps?: AgentRecordedStep[];
  liveStatus?: string;
  pendingConfirm?: AgentPendingConfirm;
}

export interface AgentLoopCallbacks {
  onFileOpen?: (path: string) => void;
  onRunStarted?: () => void;
  onFlowsChanged?: () => void;
}
