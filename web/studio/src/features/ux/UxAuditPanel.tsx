import {
  AlertCircle,
  Bug,
  CheckCircle2,
  ChevronRight,
  Compass,
  ExternalLink,
  HandHelping,
  Loader2,
  Play,
  RotateCcw,
  Send,
  Sparkles,
  Square,
  Target,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { fetchUxReport, fetchUxReports } from "@/features/ux/api";
import type { useUxExplore } from "@/features/ux/hooks/useUxExplore";
import { loadUxExploreSettings, saveUxExploreSettings } from "@/features/ux/lib/uxExploreStorage";
import { loadTurboEnabled, saveTurboEnabled } from "@/features/ux/lib/turboSettings";
import {
  getDesktopAlertPermission,
  requestDesktopAlertPermission,
} from "@/features/ux/lib/desktopNotifications";
import type { PlatformInfo, StudioSettings, UxExploreRequest, UxReportSummary } from "@/shared/types";
import { DesktopAlertSettings } from "@/features/settings/DesktopAlertSettings";
import { UxFindingsSidebar } from "./UxFindingsPanel";
import { UxLiveMirror } from "./UxLiveMirror";
import { UxStoppedSummary } from "./UxStoppedSummary";
import { CoverageStrip } from "./UxSmartStrips";

type UxExploreState = ReturnType<typeof useUxExplore>;

interface Props {
  attached: boolean;
  settings: StudioSettings | null;
  platformInfo: PlatformInfo | null;
  appId: string;
  onOpenSettings: () => void;
  explore: UxExploreState;
  launchRequest?: UxExploreRequest | null;
  onLaunchHandled?: () => void;
}

const MISSION_PRESETS = [
  "Check my app for bugs and UX issues",
  "Sign up or log in",
  "Complete a purchase",
  "Find settings",
  "Browse the main screens",
  "Exercise each menu item once and stop",
];

function scoreGrade(score: number): { label: string; tone: string } {
  if (score >= 85) return { label: "Excellent", tone: "text-success-text" };
  if (score >= 70) return { label: "Good", tone: "text-accent-hover" };
  if (score >= 50) return { label: "Fair", tone: "text-warning-text" };
  return { label: "Needs work", tone: "text-danger-text" };
}

function scoreColor(value: number): string {
  if (value >= 75) return "bg-success";
  if (value >= 50) return "bg-warning";
  return "bg-danger";
}

/** Slim score pill used in the top strip. */
function ScorePill({ label, value }: { label: string; value: number }) {
  return (
    <div className="flex items-center gap-1.5 rounded-full bg-surface-raised/60 px-2.5 py-1 ring-1 ring-surface-border/70">
      <span className={`h-1.5 w-1.5 rounded-full ${scoreColor(value)}`} />
      <span className="text-[10px] font-medium uppercase tracking-wide text-ink-muted">{label}</span>
      <span className="font-mono text-[11px] tabular-nums text-ink">{value}</span>
    </div>
  );
}

export function UxAuditPanel({
  attached,
  settings,
  platformInfo,
  appId,
  onOpenSettings,
  explore,
  launchRequest,
  onLaunchHandled,
}: Props) {
  const savedSettings = loadUxExploreSettings();
  const [mode, setMode] = useState<"open" | "mission" | "deep_review">(savedSettings.mode);
  const [mission, setMission] = useState(savedSettings.mission);
  const [turbo, setTurbo] = useState(loadTurboEnabled);
  const [history, setHistory] = useState<UxReportSummary[]>([]);
  const [freeformText, setFreeformText] = useState("");
  const [steerText, setSteerText] = useState("");
  const findingsPanelRef = useRef<HTMLDivElement>(null);

  const {
    streaming,
    liveStatus,
    tips,
    elapsedSec,
    scores,
    findings,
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
  } = explore;

  useEffect(() => {
    if (!launchRequest || streaming) return;
    const nextMode = launchRequest.mode ?? "deep_review";
    setMode(nextMode === "mission" ? "mission" : nextMode === "deep_review" ? "deep_review" : "open");
    if (launchRequest.mission) setMission(launchRequest.mission);
    onLaunchHandled?.();
    if (attached && settings?.hasApiKey) {
      void start({
        mode: nextMode,
        mission:
          launchRequest.mission ||
          (nextMode === "deep_review" ? "Check my app for bugs and UX issues" : undefined),
        appId: appId || platformInfo?.appId,
      });
    }
  }, [
    launchRequest,
    streaming,
    attached,
    settings?.hasApiKey,
    appId,
    platformInfo?.appId,
    start,
    onLaunchHandled,
  ]);

  useEffect(() => {
    saveUxExploreSettings({ mode, mission, turbo });
    saveTurboEnabled(turbo);
  }, [mode, mission, turbo]);

  useEffect(() => {
    fetchUxReports()
      .then((r) => setHistory(r.reports ?? []))
      .catch(() => {});
  }, [report, streaming]);

  const canStart = attached && settings?.hasApiKey && !streaming;
  const hasScores = scores.overall > 0 || streaming || report != null;
  const reportComplete = report?.status === "complete" || (report != null && !streaming && !!report.summary);
  const isIdle = !streaming && !report && findings.length === 0 && !error;
  const appLabel = platformInfo?.deviceName ?? appId?.split(".").pop() ?? "your app";
  const elapsedLabel = useMemo(
    () => `${Math.floor(elapsedSec / 60)}:${String(elapsedSec % 60).padStart(2, "0")}`,
    [elapsedSec],
  );

  const handleStart = async () => {
    await requestDesktopAlertPermission();
    const missionText = mission.trim();
    if (mode === "deep_review") {
      void start({
        mode: "deep_review",
        mission: missionText || "Check my app for bugs, broken navigation, and UX issues",
        appId: appId || platformInfo?.appId,
      });
      return;
    }
    void start({
      mode: mode === "mission" && missionText ? "mission" : "open",
      mission: missionText || undefined,
      turbo: turbo,
      appId: appId || platformInfo?.appId,
    });
  };

  const handleLoadHistory = (sessionId: string) => {
    void fetchUxReport(sessionId)
      .then(loadReport)
      .catch(() => {});
  };

  const overallGrade = scoreGrade(scores.overall);
  const stoppedEarly = !streaming && findings.length > 0 && !reportComplete;

  const scrollToFindings = () => {
    findingsPanelRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  };

  // ── IDLE: clean setup form, no extra columns ────────────────────────────
  if (isIdle) {
    return (
      <div className="flex h-full flex-col overflow-hidden bg-surface">
        <div className="flex-1 overflow-y-auto px-8 py-8">
          <div className="mx-auto grid max-w-5xl gap-8 lg:grid-cols-[1fr_280px]">
            <div className="min-w-0">
              <h1 className="text-xl font-semibold tracking-tight text-ink">Test your app like a user</h1>
              <p className="mt-1.5 max-w-xl text-[13px] text-ink-muted leading-relaxed">
                A smart bot opens your app, taps around, and tells you what feels broken or confusing. Watch
                it work live — you can step in any time.
              </p>

              {!settings?.hasApiKey && (
                <div className="mt-5 rounded-xl border border-warning/30 bg-warning-muted px-4 py-3 text-[13px] text-warning-text">
                  Add an AI key in{" "}
                  <button className="font-medium underline" onClick={onOpenSettings}>
                    Settings
                  </button>{" "}
                  so the bot can think.
                </div>
              )}

              {!attached && (
                <div className="mt-5 rounded-xl border border-surface-border bg-surface-hover px-4 py-3 text-[13px] text-ink-muted">
                  Connect a phone or simulator in the sidebar first.
                </div>
              )}

              {attached && getDesktopAlertPermission() !== "granted" && (
                <div className="mt-5">
                  <DesktopAlertSettings />
                </div>
              )}

              <div className="mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                <button
                  type="button"
                  onClick={() => setMode("open")}
                  className={`rounded-2xl border p-4 text-left transition-all ${
                    mode === "open"
                      ? "border-accent bg-accent-muted/40 ring-2 ring-accent/30"
                      : "border-surface-border bg-surface hover:border-ink-faint"
                  }`}
                >
                  <div className="flex items-center gap-3">
                    <div
                      className={`flex h-10 w-10 items-center justify-center rounded-xl ${
                        mode === "open" ? "bg-accent/20" : "bg-surface-hover"
                      }`}
                    >
                      <Compass
                        size={20}
                        className={mode === "open" ? "text-accent-hover" : "text-ink-muted"}
                      />
                    </div>
                    <div>
                      <p className="text-sm font-semibold text-ink">Explore freely</p>
                      <p className="text-[12px] text-ink-muted mt-0.5">Wander the app and find rough edges</p>
                    </div>
                  </div>
                </button>
                <button
                  type="button"
                  onClick={() => setMode("mission")}
                  className={`rounded-2xl border p-4 text-left transition-all ${
                    mode === "mission"
                      ? "border-accent bg-accent-muted/40 ring-2 ring-accent/30"
                      : "border-surface-border bg-surface hover:border-ink-faint"
                  }`}
                >
                  <div className="flex items-center gap-3">
                    <div
                      className={`flex h-10 w-10 items-center justify-center rounded-xl ${
                        mode === "mission" ? "bg-accent/20" : "bg-surface-hover"
                      }`}
                    >
                      <Target
                        size={20}
                        className={mode === "mission" ? "text-accent-hover" : "text-ink-muted"}
                      />
                    </div>
                    <div>
                      <p className="text-sm font-semibold text-ink">Try a specific task</p>
                      <p className="text-[12px] text-ink-muted mt-0.5">Tell the bot what you want tested</p>
                    </div>
                  </div>
                </button>
                <button
                  type="button"
                  onClick={() => setMode("deep_review")}
                  className={`rounded-2xl border p-4 text-left transition-all sm:col-span-2 xl:col-span-1 ${
                    mode === "deep_review"
                      ? "border-accent bg-accent-muted/40 ring-2 ring-accent/30"
                      : "border-surface-border bg-surface hover:border-ink-faint"
                  }`}
                >
                  <div className="flex items-center gap-3">
                    <div
                      className={`flex h-10 w-10 items-center justify-center rounded-xl ${
                        mode === "deep_review" ? "bg-accent/20" : "bg-surface-hover"
                      }`}
                    >
                      <Bug
                        size={20}
                        className={mode === "deep_review" ? "text-accent-hover" : "text-ink-muted"}
                      />
                    </div>
                    <div>
                      <p className="text-sm font-semibold text-ink">Bug hunt (deep review)</p>
                      <p className="text-[12px] text-ink-muted mt-0.5">
                        Like asking the Agent — task-first, no early stop
                      </p>
                    </div>
                  </div>
                </button>
              </div>

              {(mode === "mission" || mode === "deep_review") && (
                <div className="mt-4 space-y-2">
                  <label className="text-[12px] font-medium text-ink-secondary">
                    {mode === "deep_review" ? "What should we investigate?" : "What should the bot try?"}
                  </label>
                  <input
                    className="input w-full text-sm py-2.5"
                    placeholder={
                      mode === "deep_review"
                        ? "e.g. Check my app for bugs and broken navigation"
                        : "e.g. Add an item to cart and checkout"
                    }
                    value={mission}
                    onChange={(e) => setMission(e.target.value)}
                  />
                  <div className="flex flex-wrap gap-1.5">
                    {MISSION_PRESETS.map((preset) => (
                      <button
                        key={preset}
                        type="button"
                        className="rounded-full bg-surface-hover px-3 py-1 text-[11px] text-ink-muted hover:bg-accent-muted hover:text-accent-hover transition-colors"
                        onClick={() => setMission(preset)}
                      >
                        {preset}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {mode !== "deep_review" && (
                <div className="mt-5 flex items-center justify-between gap-3 rounded-xl border border-surface-border bg-surface-raised/40 px-4 py-3">
                  <div>
                    <p className="text-[13px] font-medium text-ink">Turbo mode</p>
                    <p className="mt-0.5 text-[11px] text-ink-muted leading-relaxed">
                      Faster taps and planning — best with a flash model like DeepSeek V4 Flash.
                    </p>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={turbo}
                    onClick={() => {
                      const next = !turbo;
                      setTurbo(next);
                      saveTurboEnabled(next);
                    }}
                    className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors ${
                      turbo ? "bg-accent" : "bg-surface-border"
                    }`}
                  >
                    <span
                      className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow transition-transform ${
                        turbo ? "translate-x-[18px]" : "translate-x-[3px]"
                      }`}
                    />
                  </button>
                </div>
              )}

              <div className="mt-6">
                <button
                  className="btn-primary w-full sm:w-auto py-3 px-8 text-sm font-medium gap-2 shadow-md shadow-accent/20 disabled:shadow-none"
                  disabled={!canStart}
                  onClick={handleStart}
                >
                  <Play size={16} fill="currentColor" />
                  {mode === "mission" && mission.trim()
                    ? "Start this task"
                    : mode === "deep_review"
                      ? "Start bug hunt"
                      : "Start testing my app"}
                </button>
              </div>

              {history.length > 0 && (
                <div className="mt-8 border-t border-surface-border pt-5">
                  <p className="mb-2 text-[11px] font-medium uppercase tracking-wider text-ink-muted">
                    Recent tests
                  </p>
                  <ul className="grid gap-1.5 sm:grid-cols-2">
                    {history.slice(0, 4).map((h) => (
                      <li key={h.sessionId}>
                        <button
                          type="button"
                          className="flex w-full items-center gap-3 rounded-xl border border-surface-border bg-surface px-3 py-2.5 text-left transition-colors hover:border-accent/30 hover:bg-accent-muted/20"
                          onClick={() => handleLoadHistory(h.sessionId)}
                        >
                          <div
                            className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-surface-raised text-[12px] font-mono font-medium tabular-nums ${
                              scoreGrade(h.overall).tone
                            }`}
                          >
                            {h.overall}
                          </div>
                          <div className="min-w-0 flex-1">
                            <p className="truncate text-[12px] font-medium text-ink">
                              {h.mission || (h.mode === "mission" ? "Custom task" : "Free explore")}
                            </p>
                            <p className="text-[10px] text-ink-faint">
                              {h.status === "in_progress" ? "Still running…" : `${h.findings} notes`}
                            </p>
                          </div>
                          <ChevronRight size={12} className="shrink-0 text-ink-faint" />
                        </button>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>

            {/* Compact device preview on the side (only if attached) */}
            {attached && (
              <div className="hidden lg:block">
                <div className="rounded-2xl border border-surface-border bg-surface-raised/40 p-4 sticky top-4">
                  <p className="mb-3 text-[10px] font-medium uppercase tracking-wider text-ink-muted">
                    Live device preview
                  </p>
                  <UxLiveMirror
                    attached={attached}
                    platformInfo={platformInfo}
                    streaming={false}
                    marks={[]}
                  />
                </div>
              </div>
            )}
          </div>
        </div>
      </div>
    );
  }

  // ── RUNNING / REPORT: fixed mirror right, scrollable findings left ────────
  return (
    <div className="flex h-full flex-col overflow-hidden bg-surface">

      {/* ── Pending ask — full-width banner ── */}
      {pendingAsk && (
        <div className="shrink-0 border-b border-surface-border bg-surface-raised/60 px-5 py-3">
          <div className="flex flex-col gap-2.5 sm:flex-row sm:items-center">
            <div className="flex flex-1 items-start gap-3">
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-surface-hover ring-1 ring-surface-border">
                <HandHelping size={15} className="text-ink-secondary" />
              </div>
              <div>
                <p className="text-[12px] font-semibold text-ink">Bot needs input</p>
                <p className="mt-0.5 text-[12px] text-ink-secondary leading-relaxed">{pendingAsk.question}</p>
              </div>
            </div>
            <div className="flex flex-wrap gap-2 sm:justify-end">
              {pendingAsk.kind === "manual_action" && (
                <button
                  className="btn-primary py-1.5 px-3 text-xs gap-1.5"
                  onClick={() => void answerAsk({ approved: true })}
                >
                  <CheckCircle2 size={13} /> Done
                </button>
              )}
              {pendingAsk.kind === "confirm" && (
                <>
                  <button className="btn-primary py-1.5 px-3 text-xs" onClick={() => void answerAsk({ approved: true })}>
                    Keep going
                  </button>
                  <button className="btn-ghost py-1.5 px-3 text-xs" onClick={() => void answerAsk({ approved: false })}>
                    Stop
                  </button>
                </>
              )}
              {pendingAsk.kind === "choice" &&
                pendingAsk.choices?.map((c) => (
                  <button
                    key={c.id}
                    className="btn-ghost py-1.5 px-3 text-xs ring-1 ring-surface-border"
                    onClick={() => void answerAsk({ choiceId: c.id, approved: true })}
                  >
                    {c.label}
                  </button>
                ))}
              {pendingAsk.kind === "freeform" && (
                <div className="flex w-full min-w-[220px] gap-2">
                  <input
                    className="input flex-1 text-xs py-1.5"
                    value={freeformText}
                    onChange={(e) => setFreeformText(e.target.value)}
                    placeholder="Type your answer…"
                    onKeyDown={(e) => {
                      if (e.key === "Enter" && freeformText.trim()) {
                        void answerAsk({ text: freeformText, approved: true });
                        setFreeformText("");
                      }
                    }}
                  />
                  <button
                    className="btn-primary py-1.5 px-3 text-xs"
                    onClick={() => { void answerAsk({ text: freeformText, approved: true }); setFreeformText(""); }}
                  >
                    Send
                  </button>
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* ── Coverage strip ── */}
      <CoverageStrip
        planner={planner ?? null}
        visitedCount={planner?.visitedScreens?.length ?? 0}
        knownCount={
          planner?.unvisitedTargets
            ? (planner.visitedScreens?.length ?? 0) + planner.unvisitedTargets.length
            : 0
        }
      />

      {/* ── Toolbar: status · scores · timer · stop ── */}
      <div className="shrink-0 flex h-11 items-center gap-3 border-b border-surface-border bg-surface px-4">
        <div className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-md ${streaming ? "bg-surface-hover" : "bg-surface-hover"}`}>
          {streaming ? (
            <Loader2 size={13} className="animate-spin text-accent-hover" />
          ) : (
            <CheckCircle2 size={13} className="text-success-text" />
          )}
        </div>

        <div className="min-w-0 flex-1">
          <p className="text-[12px] font-medium text-ink truncate">
            {streaming ? `Testing ${appLabel}` : reportComplete ? "Test complete" : "Saved test"}
          </p>
        </div>

        {hasScores && (
          <div className="flex items-center gap-1">
            <span className="text-[10px] text-ink-muted">Score</span>
            <span className={`font-mono text-[12px] font-semibold tabular-nums ${overallGrade.tone}`}>
              {scores.overall || "—"}
            </span>
            <div className="hidden xl:flex items-center gap-1.5 ml-1">
              <ScorePill label="Cov" value={scores.coverage} />
              <ScorePill label="Stab" value={scores.stability} />
              <ScorePill label="Fric" value={scores.friction} />
              <ScorePill label="Clar" value={scores.clarity} />
            </div>
          </div>
        )}

        {streaming && (
          <span className="font-mono text-[11px] text-ink-muted tabular-nums">{elapsedLabel}</span>
        )}

        {streaming ? (
          <button type="button" className="btn-ghost py-1 px-2.5 text-[11px] gap-1" onClick={() => stop()}>
            <Square size={11} /> Stop
          </button>
        ) : (
          <button type="button" className="btn-ghost py-1 px-2.5 text-[11px] gap-1" onClick={reset}>
            <RotateCcw size={11} /> New test
          </button>
        )}
        {reportComplete && report && (
          <a
            href={`/ux-reports/${report.sessionId}.html`}
            target="_blank"
            rel="noreferrer"
            className="btn-ghost py-1 px-2.5 text-[11px] gap-1"
          >
            Full report <ExternalLink size={10} />
          </a>
        )}
      </div>

      {/* ── Error banner ── */}
      {error && (
        <div className="shrink-0 flex items-start gap-2 border-b border-danger/20 bg-danger-muted/50 px-4 py-2 text-[12px] text-danger-text">
          <AlertCircle size={13} className="shrink-0 mt-0.5" />
          {error}
        </div>
      )}

      {stoppedEarly && (
        <UxStoppedSummary
          findings={findings}
          sessionId={sessionId}
          summary={report?.summary}
          onViewFindings={scrollToFindings}
        />
      )}

      {/* ── Two-column body ── */}
      <div className="flex flex-1 min-h-0">

        {/* LEFT: scrollable findings + steer input */}
        <div className="flex w-[320px] shrink-0 flex-col border-r border-surface-border bg-surface">
          <div className="flex-1 min-h-0 overflow-y-auto" ref={findingsPanelRef}>
            <UxFindingsSidebar findings={findings} streaming={streaming} />
          </div>

          {/* Footer: tips + steer */}
          <div className="shrink-0 border-t border-surface-border">
            {streaming && tips.length > 0 && (
              <div className="flex flex-col gap-1 px-4 py-2.5 border-b border-surface-border/50">
                <div className="flex items-center gap-1.5 mb-0.5">
                  <Sparkles size={10} className="text-ink-faint" />
                  <span className="text-[9px] uppercase tracking-wider text-ink-faint font-medium">Observations</span>
                </div>
                {tips.slice(0, 5).map((tip, i) => (
                  <p key={`${i}-${tip.slice(0, 16)}`} className="tip-enter text-[11px] text-ink-muted leading-snug">
                    {tip}
                  </p>
                ))}
              </div>
            )}

            {streaming && (
              <form
                className="flex items-center gap-2 px-3 py-2.5"
                onSubmit={(e) => {
                  e.preventDefault();
                  void steer(steerText);
                  setSteerText("");
                }}
              >
                <input
                  className="input min-w-0 flex-1 py-1.5 text-xs"
                  placeholder="Steer the bot…"
                  value={steerText}
                  onChange={(e) => setSteerText(e.target.value)}
                />
                <button
                  type="submit"
                  className="btn-ghost p-1.5 text-[11px]"
                  disabled={!steerText.trim()}
                  aria-label="Steer"
                >
                  <Send size={13} />
                </button>
              </form>
            )}
          </div>
        </div>

        {/* RIGHT: mirror — fixed, fills remaining space */}
        <section className="flex flex-1 min-w-0 items-center justify-center bg-surface px-4 py-4">
          <UxLiveMirror
            attached={attached}
            platformInfo={platformInfo}
            streaming={streaming}
            liveStatus={liveStatus}
            lastStepDesc={lastStepDesc}
            marks={marks}
            pendingIntent={pendingIntent}
            mirrorPhase={mirrorPhase}
            fill
          />
        </section>
      </div>
    </div>
  );
}
