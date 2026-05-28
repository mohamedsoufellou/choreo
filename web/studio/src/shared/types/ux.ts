export interface UxScores {
  overall: number;
  coverage: number;
  stability: number;
  friction: number;
  clarity: number;
}

export interface UxFinding {
  id: string;
  severity: "blocker" | "major" | "minor" | "positive";
  category: string;
  screen?: string;
  description: string;
  stepIndex?: number;
  recordedAt?: string;
  /** "critic" when the server-side heuristic detected this without the LLM. */
  source?: "critic" | "model";
}

export interface UxPlannerStatus {
  visitedScreens?: string[];
  unvisitedTargets?: Array<{ screen: string; from?: string; via?: string; elements?: string[] }>;
  coveragePct?: number;
  noNewScreenSteps?: number;
  saturated?: boolean;
  stopReason?: string;
  hint?: string;
}

export interface UxReport {
  sessionId: string;
  appId: string;
  mission?: string;
  mode: string;
  startedAt: string;
  endedAt: string;
  durationMs: number;
  scores: UxScores;
  findings: UxFinding[];
  metrics: {
    screensVisited: number;
    stepsTaken: number;
    stuckEvents: number;
    helpRequests: number;
    backCount: number;
    stepFailures: number;
  };
  summary?: string;
  file?: string;
  status?: "in_progress" | "complete";
}

export interface UxReportSummary {
  sessionId: string;
  appId: string;
  mission?: string;
  mode: string;
  startedAt: string;
  endedAt: string;
  overall: number;
  findings: number;
  status?: string;
  file: string;
}

export interface UxExploreRequest {
  mission?: string;
  mode?: "open" | "mission" | "deep_review" | "turbo";
  turbo?: boolean;
  appId?: string;
}

export interface AgentIntent {
  phase: string;
  intent?: string;
  target?: string;
  screen?: string;
  x?: number;
  y?: number;
}

export interface BotMark {
  id: number;
  kind: "tap" | "swipe";
  xPct: number;
  yPct: number;
  endXPct?: number;
  endYPct?: number;
  label?: string;
}

export interface UxAskChoice {
  id: string;
  label: string;
}

export interface UxPendingAsk {
  id: string;
  kind: "manual_action" | "choice" | "freeform" | "confirm";
  question: string;
  choices?: UxAskChoice[];
}

export type UxStreamEvent =
  | { type: "status"; message: string; phase?: string; sessionId?: string; mode?: string }
  | { type: "text"; text: string }
  | { type: "tool_start"; name: string; input?: unknown }
  | { type: "tool_result"; name: string; result?: unknown }
  | { type: "confirm_ask"; id: string; kind: UxPendingAsk["kind"]; question: string; choices?: UxAskChoice[] }
  | { type: "finding_recorded"; finding: UxFinding; source?: "critic" | "model" }
  | { type: "ux_score"; scores: UxScores }
  | { type: "ux_planner"; planner: UxPlannerStatus }
  | { type: "ux_report"; report: UxReport; file?: string; htmlUrl?: string }
  | { type: "ux_summary"; summary: string; sessionId: string; scores?: UxScores; file?: string }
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
  | { type: "ux_tips"; tips: string[]; screen?: string; summary?: string }
  | { type: "error"; message: string }
  | { type: "done" };
