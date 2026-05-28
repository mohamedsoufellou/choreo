import type { UxActivityItem } from "@/features/ux/hooks/useUxExplore";
import type { UxExploreRequest, UxFinding, UxPendingAsk, UxReport, UxScores } from "@/shared/types";

const SNAPSHOT_KEY = "choreo-ux-explore-snapshot";
const SETTINGS_KEY = "choreo-ux-explore-settings";

export interface UxExploreSettings {
  mode: "open" | "mission" | "deep_review";
  mission: string;
  turbo: boolean;
}

export interface UxExploreSnapshot {
  sessionId: string | null;
  scores: UxScores;
  findings: UxFinding[];
  activity: UxActivityItem[];
  report: UxReport | null;
  error: string;
  liveStatus?: string;
  tips?: string[];
  pendingAsk: UxPendingAsk | null;
  streaming: boolean;
  lastRequest?: UxExploreRequest;
  updatedAt: number;
}

const defaultScores: UxScores = {
  overall: 0,
  coverage: 0,
  stability: 0,
  friction: 0,
  clarity: 0,
};

export function loadUxExploreSettings(): UxExploreSettings {
  try {
    const raw = localStorage.getItem(SETTINGS_KEY);
    if (!raw) return { mode: "open", mission: "", turbo: false };
    const parsed = JSON.parse(raw) as UxExploreSettings;
    return {
      mode: parsed.mode === "mission" ? "mission" : parsed.mode === "deep_review" ? "deep_review" : "open",
      mission: parsed.mission ?? "",
      turbo: !!parsed.turbo,
    };
  } catch {
    return { mode: "open", mission: "", turbo: false };
  }
}

export function saveUxExploreSettings(settings: UxExploreSettings) {
  localStorage.setItem(SETTINGS_KEY, JSON.stringify(settings));
}

export function loadUxExploreSnapshot(): UxExploreSnapshot | null {
  try {
    const raw = localStorage.getItem(SNAPSHOT_KEY);
    if (!raw) return null;
    return JSON.parse(raw) as UxExploreSnapshot;
  } catch {
    return null;
  }
}

export function saveUxExploreSnapshot(snapshot: Partial<UxExploreSnapshot>) {
  const prev = loadUxExploreSnapshot();
  const next: UxExploreSnapshot = {
    sessionId: snapshot.sessionId ?? prev?.sessionId ?? null,
    scores: snapshot.scores ?? prev?.scores ?? defaultScores,
    findings: snapshot.findings ?? prev?.findings ?? [],
    activity: snapshot.activity ?? prev?.activity ?? [],
    report: snapshot.report !== undefined ? snapshot.report : (prev?.report ?? null),
    error: snapshot.error ?? prev?.error ?? "",
    liveStatus: snapshot.liveStatus ?? prev?.liveStatus,
    tips: snapshot.tips ?? prev?.tips ?? [],
    pendingAsk: snapshot.pendingAsk !== undefined ? snapshot.pendingAsk : (prev?.pendingAsk ?? null),
    streaming: snapshot.streaming ?? prev?.streaming ?? false,
    lastRequest: snapshot.lastRequest ?? prev?.lastRequest,
    updatedAt: Date.now(),
  };
  localStorage.setItem(SNAPSHOT_KEY, JSON.stringify(next));
}

export function clearUxExploreSnapshot() {
  localStorage.removeItem(SNAPSHOT_KEY);
}
