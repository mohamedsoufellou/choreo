import { useCallback, useEffect, useRef, useState } from "react";
import {
  answerUxAsk,
  fetchUxReport,
  steerUxExplore,
  stopUxExplore,
  streamUxExplore,
} from "@/features/ux/api";
import {
  clearUxExploreSnapshot,
  loadUxExploreSnapshot,
  saveUxExploreSnapshot,
} from "@/features/ux/lib/uxExploreStorage";
import { normalizeUxAskKind } from "@/features/ux/lib/uxAskKind";
import { showUxFindingDesktopNotification } from "@/features/ux/lib/desktopNotifications";
import type {
  AgentIntent,
  BotMark,
  UxExploreRequest,
  UxFinding,
  UxPendingAsk,
  UxPlannerStatus,
  UxReport,
  UxScores,
} from "@/shared/types";

export interface UxActivityItem {
  id: string;
  kind: "status" | "tool" | "step" | "finding";
  label: string;
  detail?: string;
  at: number;
}

const defaultScores: UxScores = {
  overall: 0,
  coverage: 0,
  stability: 0,
  friction: 0,
  clarity: 0,
};

function hydratePendingAsk(p: UxPendingAsk | null | undefined): UxPendingAsk | null {
  if (!p?.id || !String(p.question ?? "").trim()) return null;
  return {
    ...p,
    kind: normalizeUxAskKind(p.kind),
  };
}

function snapshotFromState(state: {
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
}) {
  saveUxExploreSnapshot({
    sessionId: state.sessionId,
    scores: state.scores,
    findings: state.findings,
    activity: state.activity,
    report: state.report,
    error: state.error,
    liveStatus: state.liveStatus,
    tips: state.tips,
    pendingAsk: state.pendingAsk,
    streaming: state.streaming,
    lastRequest: state.lastRequest,
  });
}

function shouldNotifyFinding(severity: UxFinding["severity"]): boolean {
  return severity === "blocker" || severity === "major";
}

function parseCoordsFromYaml(
  yaml: string,
): { kind: "tap" | "swipe"; x: number; y: number; endX?: number; endY?: number } | null {
  if (!yaml) return null;
  const trimmed = yaml.trim();
  const tap = trimmed.match(/tapOnPoint\s*:\s*\{[^}]*x\s*:\s*(-?\d+)[^}]*y\s*:\s*(-?\d+)/i);
  if (tap) return { kind: "tap", x: Number(tap[1]), y: Number(tap[2]) };
  const swipe = trimmed.match(
    /swipe\s*:\s*\{[^}]*startX\s*:\s*(-?\d+)[^}]*startY\s*:\s*(-?\d+)[^}]*endX\s*:\s*(-?\d+)[^}]*endY\s*:\s*(-?\d+)/i,
  );
  if (swipe) {
    return {
      kind: "swipe",
      x: Number(swipe[1]),
      y: Number(swipe[2]),
      endX: Number(swipe[3]),
      endY: Number(swipe[4]),
    };
  }
  return null;
}

function friendlyStepDesc(yaml: string, fallback?: string): string {
  if (fallback && fallback.trim()) return fallback.replace(/^- /, "");
  const t = yaml.trim().replace(/^- /, "");
  if (/^back/i.test(t)) return "Going back…";
  if (/^scroll/i.test(t)) return "Scrolling…";
  if (/^swipe/i.test(t)) return "Swiping…";
  const tap = t.match(/^tapOn:\s*"?([^"]+)"?/i);
  if (tap) return `Tapping “${tap[1]}”…`;
  return t.length <= 60 ? t : t.slice(0, 60) + "…";
}

export type { BotMark, AgentIntent };

export function useUxExplore(platformInfo?: { screenWidth?: number; screenHeight?: number } | null) {
  const saved = loadUxExploreSnapshot();
  const [streaming, setStreaming] = useState(saved?.streaming ?? false);
  const [liveStatus, setLiveStatus] = useState<string | undefined>(saved?.liveStatus);
  const [tips, setTips] = useState<string[]>(saved?.tips ?? []);
  const [elapsedSec, setElapsedSec] = useState(0);
  const [scores, setScores] = useState<UxScores>(saved?.scores ?? defaultScores);
  const [findings, setFindings] = useState<UxFinding[]>(saved?.findings ?? []);
  const [activity, setActivity] = useState<UxActivityItem[]>(saved?.activity ?? []);
  const [pendingAsk, setPendingAsk] = useState<UxPendingAsk | null>(hydratePendingAsk(saved?.pendingAsk));
  const [report, setReport] = useState<UxReport | null>(saved?.report ?? null);
  const [error, setError] = useState(saved?.error ?? "");
  const [sessionId, setSessionId] = useState<string | null>(saved?.sessionId ?? null);
  const [planner, setPlanner] = useState<UxPlannerStatus | null>(null);
  const [pendingIntent, setPendingIntent] = useState<AgentIntent | null>(null);
  const [mirrorPhase, setMirrorPhase] = useState<"thinking" | "reading" | "acting" | "steer">("thinking");
  const [marks, setMarks] = useState<BotMark[]>([]);
  const [lastStepDesc, setLastStepDesc] = useState("");
  const markIdRef = useRef(0);
  const seenStepIdsRef = useRef<Set<string>>(new Set());
  const lastStepIdRef = useRef<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const seqRef = useRef(saved?.activity?.length ?? 0);
  const lastRequestRef = useRef<UxExploreRequest | undefined>(saved?.lastRequest);
  const restoredRef = useRef(false);
  const startedAtRef = useRef<number | null>(null);
  const stopGenRef = useRef(0);
  const notifiedFindingIdsRef = useRef<Set<string>>(new Set((saved?.findings ?? []).map((f) => f.id)));

  const notifyFinding = useCallback((finding: UxFinding) => {
    if (!shouldNotifyFinding(finding.severity)) return;
    if (notifiedFindingIdsRef.current.has(finding.id)) return;
    notifiedFindingIdsRef.current.add(finding.id);
    showUxFindingDesktopNotification(finding);
  }, []);

  const persist = useCallback(
    (patch: Partial<Parameters<typeof snapshotFromState>[0]>) => {
      snapshotFromState({
        sessionId: patch.sessionId ?? sessionId,
        scores: patch.scores ?? scores,
        findings: patch.findings ?? findings,
        activity: patch.activity ?? activity,
        report: patch.report !== undefined ? patch.report : report,
        error: patch.error ?? error,
        liveStatus: patch.liveStatus ?? liveStatus,
        tips: patch.tips ?? tips,
        pendingAsk: patch.pendingAsk !== undefined ? patch.pendingAsk : pendingAsk,
        streaming: patch.streaming ?? streaming,
        lastRequest: patch.lastRequest ?? lastRequestRef.current,
      });
    },
    [sessionId, scores, findings, activity, report, error, liveStatus, tips, pendingAsk, streaming],
  );

  useEffect(() => {
    if (!streaming) {
      startedAtRef.current = null;
      return;
    }
    if (startedAtRef.current == null) {
      startedAtRef.current = Date.now();
    }
    const tick = () => {
      if (startedAtRef.current != null) {
        setElapsedSec(Math.floor((Date.now() - startedAtRef.current) / 1000));
      }
    };
    tick();
    const id = window.setInterval(tick, 1000);
    return () => window.clearInterval(id);
  }, [streaming]);

  useEffect(() => {
    if (restoredRef.current) return;
    restoredRef.current = true;
    const snap = loadUxExploreSnapshot();
    if (!snap?.sessionId) return;
    if (snap.streaming) {
      setStreaming(false);
      persist({ streaming: false });
    }
    if (snap.report?.status === "complete") return;
    fetchUxReport(snap.sessionId)
      .then((serverReport) => {
        setReport(serverReport.status === "complete" ? serverReport : null);
        setScores(serverReport.scores ?? snap.scores);
        setFindings(serverReport.findings ?? snap.findings);
        setSessionId(serverReport.sessionId);
        if (serverReport.status === "complete") {
          setReport(serverReport);
          setStreaming(false);
          persist({
            report: serverReport,
            scores: serverReport.scores,
            findings: serverReport.findings,
            sessionId: serverReport.sessionId,
            streaming: false,
          });
        }
      })
      .catch(() => {});
  }, [persist]);

  const pushActivity = useCallback(
    (item: Omit<UxActivityItem, "id" | "at">) => {
      seqRef.current += 1;
      setActivity((prev) => {
        const next = [...prev.slice(-80), { ...item, id: `a-${seqRef.current}`, at: Date.now() }];
        persist({ activity: next });
        return next;
      });
    },
    [persist],
  );

  const addMark = useCallback(
    (coords: {
      kind: "tap" | "swipe";
      x: number;
      y: number;
      endX?: number;
      endY?: number;
      label?: string;
    }) => {
      const w = platformInfo?.screenWidth ?? 0;
      const h = platformInfo?.screenHeight ?? 0;
      if (w === 0 || h === 0) return;
      markIdRef.current += 1;
      const id = markIdRef.current;
      const mark: BotMark = {
        id,
        kind: coords.kind,
        xPct: (coords.x / w) * 100,
        yPct: (coords.y / h) * 100,
        endXPct: coords.endX != null ? (coords.endX / w) * 100 : undefined,
        endYPct: coords.endY != null ? (coords.endY / h) * 100 : undefined,
        label: coords.label,
      };
      setMarks((prev) => [...prev, mark].slice(-6));
      window.setTimeout(() => {
        setMarks((prev) => prev.filter((m) => m.id !== id));
      }, 1500);
    },
    [platformInfo],
  );

  const recordStepEvent = useCallback(
    (stepId: string, yaml: string, desc?: string, x?: number, y?: number) => {
      if (seenStepIdsRef.current.has(stepId)) return;
      seenStepIdsRef.current.add(stepId);
      const description = friendlyStepDesc(yaml, desc);
      lastStepIdRef.current = stepId;
      setLastStepDesc(description);
      window.setTimeout(() => {
        if (lastStepIdRef.current === stepId) setLastStepDesc("");
      }, 3000);
      if (x != null && y != null && x > 0 && y > 0) {
        addMark({ kind: "tap", x, y, label: description });
      } else {
        const parsed = parseCoordsFromYaml(yaml);
        if (parsed) addMark(parsed);
      }
    },
    [addMark],
  );

  const loadReport = useCallback(
    (next: UxReport) => {
      setReport(next);
      setScores(next.scores ?? defaultScores);
      setFindings(next.findings ?? []);
      setSessionId(next.sessionId);
      setStreaming(false);
      setPendingAsk(null);
      setTips([]);
      setError("");
      persist({
        report: next,
        scores: next.scores,
        findings: next.findings,
        sessionId: next.sessionId,
        streaming: false,
        pendingAsk: null,
        tips: [],
        error: "",
      });
    },
    [persist],
  );

  const start = useCallback(
    async (req: UxExploreRequest) => {
      if (streaming) return;
      lastRequestRef.current = req;
      setError("");
      setReport(null);
      setFindings([]);
      setActivity([]);
      setScores(defaultScores);
      setPendingAsk(null);
      setTips([]);
      setElapsedSec(0);
      startedAtRef.current = Date.now();
      setStreaming(true);
      setLiveStatus("Starting…");
      setPlanner(null);
      setPendingIntent(null);
      setMirrorPhase("thinking");
      setMarks([]);
      setLastStepDesc("");
      seenStepIdsRef.current = new Set();
      lastStepIdRef.current = null;
      notifiedFindingIdsRef.current = new Set();
      persist({
        error: "",
        report: null,
        findings: [],
        activity: [],
        scores: defaultScores,
        pendingAsk: null,
        tips: [],
        streaming: true,
        liveStatus: "Starting…",
        lastRequest: req,
      });

      abortRef.current?.abort();
      const controller = new AbortController();
      abortRef.current = controller;

      try {
        for await (const ev of streamUxExplore(req, controller.signal)) {
          switch (ev.type) {
            case "status":
              setLiveStatus(ev.message);
              if (ev.phase === "thinking") setMirrorPhase("thinking");
              else if (ev.phase === "steer") setMirrorPhase("steer");
              else if (ev.phase === "tools") setMirrorPhase("acting");
              if (ev.sessionId) {
                setSessionId(ev.sessionId);
                persist({ liveStatus: ev.message, sessionId: ev.sessionId });
              } else {
                persist({ liveStatus: ev.message });
              }
              pushActivity({ kind: "status", label: ev.message });
              break;
            case "text":
              pushActivity({ kind: "status", label: ev.text.slice(0, 120) });
              break;
            case "tool_start":
              if (ev.name === "observe_screen") {
                setMirrorPhase("reading");
                setPendingIntent({ phase: "reading", intent: "observe" });
              } else if (ev.name === "perform_step") {
                setMirrorPhase("acting");
              }
              pushActivity({ kind: "tool", label: ev.name, detail: JSON.stringify(ev.input ?? {}) });
              break;
            case "agent_intent": {
              const intent: AgentIntent = {
                phase: ev.phase,
                intent: ev.intent,
                target: ev.target,
                screen: ev.screen,
                x: ev.x,
                y: ev.y,
              };
              setPendingIntent(intent);
              if (ev.phase === "reading") setMirrorPhase("reading");
              else if (ev.phase === "perform_step") setMirrorPhase("acting");
              break;
            }
            case "tool_result":
              break;
            case "ux_tips":
              setTips(ev.tips ?? []);
              persist({ tips: ev.tips ?? [] });
              break;
            case "confirm_ask": {
              const nk = normalizeUxAskKind(ev.kind);
              const ask = {
                id: ev.id,
                kind: nk,
                question: ev.question,
                choices: ev.choices,
              };
              setPendingAsk(ask);
              setLiveStatus("Waiting for your help…");
              persist({
                pendingAsk: ask,
                liveStatus: "Waiting for your help…",
              });
              break;
            }
            case "finding_recorded": {
              const finding = { ...ev.finding, source: ev.source ?? ev.finding.source ?? "model" };
              notifyFinding(finding);
              setFindings((prev) => {
                const next = [...prev, finding];
                persist({ findings: next });
                return next;
              });
              pushActivity({
                kind: "finding",
                label: `[${finding.severity}] ${finding.category}`,
                detail: finding.description,
              });
              break;
            }
            case "ux_score":
              setScores(ev.scores);
              persist({ scores: ev.scores });
              break;
            case "ux_planner":
              setPlanner(ev.planner ?? null);
              break;
            case "ux_report":
              setReport(ev.report);
              setScores(ev.report.scores);
              setFindings(ev.report.findings ?? []);
              setLiveStatus("Report ready");
              persist({
                report: ev.report,
                scores: ev.report.scores,
                findings: ev.report.findings ?? [],
                liveStatus: "Report ready",
                sessionId: ev.report.sessionId,
              });
              break;
            case "ux_summary": {
              const partial: UxReport = {
                sessionId: ev.sessionId,
                appId: report?.appId ?? "",
                mode: report?.mode ?? lastRequestRef.current?.mode ?? "open",
                startedAt: report?.startedAt ?? new Date().toISOString(),
                endedAt: new Date().toISOString(),
                durationMs: 0,
                scores: ev.scores ?? scores,
                findings,
                metrics: report?.metrics ?? {
                  screensVisited: 0,
                  stepsTaken: 0,
                  stuckEvents: 0,
                  helpRequests: 0,
                  backCount: 0,
                  stepFailures: 0,
                },
                summary: ev.summary,
                status: "in_progress",
              };
              setReport(partial);
              if (ev.scores) setScores(ev.scores);
              setLiveStatus("Summary ready");
              persist({
                report: partial,
                scores: ev.scores ?? scores,
                liveStatus: "Summary ready",
                sessionId: ev.sessionId,
              });
              break;
            }
            case "step_recorded": {
              seqRef.current += 1;
              const stepId = `step-${seqRef.current}`;
              pushActivity({ kind: "step", label: ev.desc ?? ev.yaml, detail: ev.yaml });
              recordStepEvent(stepId, ev.yaml, ev.desc, ev.x, ev.y);
              setPendingIntent(null);
              break;
            }
            case "error":
              setError(ev.message);
              persist({ error: ev.message });
              break;
            case "done":
              setLiveStatus(undefined);
              persist({ liveStatus: undefined, streaming: false, pendingAsk: null });
              break;
          }
        }
      } catch (e) {
        if (!controller.signal.aborted) {
          const msg = e instanceof Error ? e.message : "UX exploration failed";
          setError(msg);
          persist({ error: msg });
        }
      } finally {
        setStreaming(false);
        setPendingAsk(null);
        setLiveStatus(undefined);
        abortRef.current = null;
        persist({ streaming: false, pendingAsk: null, liveStatus: undefined });
      }
    },
    [streaming, pushActivity, persist, notifyFinding, recordStepEvent],
  );

  const answerAsk = useCallback(
    async (answer: { approved?: boolean; choiceId?: string; text?: string }) => {
      if (!pendingAsk) return;
      const id = pendingAsk.id;
      const restored = pendingAsk;
      setPendingAsk(null);
      setLiveStatus("Resuming exploration…");
      persist({ pendingAsk: null, liveStatus: "Resuming exploration…" });
      try {
        await answerUxAsk(id, answer);
      } catch (e) {
        const msg = e instanceof Error ? e.message : "Could not send answer — try Stop on the toolbar";
        setError(msg);
        setPendingAsk(restored);
        persist({ error: msg, pendingAsk: restored, liveStatus: "Waiting for your help…" });
      }
    },
    [pendingAsk, persist],
  );

  const stop = useCallback(
    (opts?: { fetchReport?: boolean }) => {
      const fetchReport = opts?.fetchReport !== false;
      const gen = ++stopGenRef.current;
      const sid = sessionId;
      abortRef.current?.abort();
      void stopUxExplore();
      setStreaming(false);
      setPendingAsk(null);
      setPendingIntent(null);
      setMirrorPhase("thinking");
      setLiveStatus(undefined);
      persist({ streaming: false, pendingAsk: null, liveStatus: undefined });

      if (fetchReport && sid) {
        window.setTimeout(() => {
          if (gen !== stopGenRef.current) return;
          void fetchUxReport(sid)
            .then((serverReport) => {
              if (gen !== stopGenRef.current) return;
              if (!serverReport?.sessionId) return;
              setReport(serverReport);
              setScores(serverReport.scores ?? defaultScores);
              setFindings(serverReport.findings ?? []);
              setSessionId(serverReport.sessionId);
              persist({
                report: serverReport,
                scores: serverReport.scores ?? defaultScores,
                findings: serverReport.findings ?? [],
                sessionId: serverReport.sessionId,
                streaming: false,
              });
            })
            .catch(() => {});
        }, 500);
      }
    },
    [persist, sessionId],
  );

  const reset = useCallback(() => {
    stopGenRef.current += 1;
    stop({ fetchReport: false });
    setReport(null);
    setFindings([]);
    setActivity([]);
    setScores(defaultScores);
    setTips([]);
    setError("");
    setSessionId(null);
    setElapsedSec(0);
    setPlanner(null);
    setPendingIntent(null);
    setMirrorPhase("thinking");
    setMarks([]);
    setLastStepDesc("");
    setLiveStatus(undefined);
    setPendingAsk(null);
    setStreaming(false);
    clearUxExploreSnapshot();
    notifiedFindingIdsRef.current = new Set();
  }, [stop]);

  const steer = useCallback(
    async (message: string) => {
      const text = message.trim();
      if (!text || !streaming) return;
      try {
        await steerUxExplore(text);
        setLiveStatus(`Steering: ${text.slice(0, 80)}`);
        persist({ liveStatus: `Steering: ${text.slice(0, 80)}` });
      } catch (e) {
        const msg = e instanceof Error ? e.message : "Could not send steering note";
        setError(msg);
        persist({ error: msg });
      }
    },
    [streaming, persist],
  );

  return {
    streaming,
    liveStatus,
    tips,
    elapsedSec,
    scores,
    findings,
    activity,
    pendingAsk,
    report,
    error,
    sessionId,
    planner,
    pendingIntent,
    mirrorPhase,
    marks,
    lastStepDesc,
    start,
    answerAsk,
    stop,
    reset,
    loadReport,
    steer,
  };
}
