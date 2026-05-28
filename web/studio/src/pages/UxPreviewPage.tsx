import { CheckCircle2, ExternalLink, Loader2, RotateCcw, Sparkles, Square } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { UxFindingsPanel } from "@/features/ux/UxFindingsPanel";
import { UxStoppedSummary } from "@/features/ux/UxStoppedSummary";
import { CoverageStrip } from "@/features/ux/UxSmartStrips";
import { countFindings } from "@/features/ux/lib/uxFindings";
import {
  requestDesktopAlertPermission,
  showUxFindingDesktopNotification,
  sendTestDesktopNotification,
} from "@/features/ux/lib/desktopNotifications";
import type { UxFinding, UxPlannerStatus, UxScores } from "@/shared/types";

type Scenario = "running" | "stopped" | "complete";

const MOCK_SCORES: UxScores = {
  overall: 44,
  coverage: 16,
  stability: 92,
  friction: 27,
  clarity: 40,
};

const BASE_FINDINGS: UxFinding[] = [
  {
    id: "f-blocker-back",
    severity: "blocker",
    category: "navigation",
    screen: "Broken back header",
    description: "Pressing 'Back' did not navigate back; the screen remained identical.",
    source: "critic",
  },
  {
    id: "f-major-loop",
    severity: "major",
    category: "navigation",
    screen: "Circular nav trap",
    description: "This screen has been visited 4 times — the bot appears to be bouncing in circles.",
    source: "critic",
  },
  {
    id: "f-major-stuck",
    severity: "major",
    category: "exploration",
    description: "6 actions in a row without reaching a new screen.",
    source: "critic",
  },
  {
    id: "f-major-home",
    severity: "major",
    category: "navigation",
    screen: "Home tab",
    description: "Tapping 'Home' did not visibly change the screen.",
    source: "model",
  },
  {
    id: "f-minor-whatsapp",
    severity: "minor",
    category: "support",
    description: "Support is entirely WhatsApp-based with no in-app help.",
    source: "model",
  },
];

const EXTRA_FINDINGS: UxFinding[] = [
  {
    id: "f-blocker-dead",
    severity: "blocker",
    category: "interaction",
    screen: "Dead end",
    description: "Primary action button is visible but does not respond to taps.",
    source: "critic",
  },
  {
    id: "f-positive-checklist",
    severity: "positive",
    category: "clarity",
    screen: "Healthy checklist",
    description: "Form labels are clear and validation messages are helpful.",
    source: "model",
  },
];

const MOCK_PLANNER: UxPlannerStatus = {
  visitedScreens: ["home", "menu", "broken-back", "circular-trap"],
  unvisitedTargets: [{ screen: "settings", from: "menu", via: "gear icon" }],
  coveragePct: 72,
  noNewScreenSteps: 4,
  saturated: false,
};

function scoreColor(value: number): string {
  if (value >= 75) return "bg-success";
  if (value >= 50) return "bg-warning";
  return "bg-danger";
}

function ScorePill({ label, value }: { label: string; value: number }) {
  return (
    <div className="flex items-center gap-1.5 rounded-full bg-surface-raised/60 px-2.5 py-1 ring-1 ring-surface-border/70">
      <span className={`h-1.5 w-1.5 rounded-full ${scoreColor(value)}`} />
      <span className="text-[10px] font-medium uppercase tracking-wide text-ink-muted">{label}</span>
      <span className="font-mono text-[11px] tabular-nums text-ink">{value}</span>
    </div>
  );
}

function MockPhone() {
  return (
    <div className="relative mx-auto aspect-[9/19.5] w-[min(280px,100%)] rounded-[2rem] border-[6px] border-zinc-800 bg-zinc-950 shadow-2xl shadow-black/40">
      <div className="absolute left-1/2 top-2 h-5 w-24 -translate-x-1/2 rounded-full bg-zinc-900" />
      <div className="flex h-full flex-col overflow-hidden rounded-[1.6rem] bg-white p-4 pt-8">
        <p className="text-center text-[11px] font-semibold text-zinc-800">App Tester Harness</p>
        <p className="mt-1 text-center text-[9px] text-zinc-500">Preview — no device needed</p>
        <ul className="mt-4 space-y-2 text-[10px] text-zinc-700">
          {["Healthy checklist", "Broken back header", "Circular nav trap", "Dead end"].map((row) => (
            <li key={row} className="rounded-lg border border-zinc-200 px-2 py-1.5">
              {row}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

export default function UxPreviewPage() {
  const [scenario, setScenario] = useState<Scenario>("running");
  const [findings, setFindings] = useState<UxFinding[]>(BASE_FINDINGS);
  const [findingsExpanded, setFindingsExpanded] = useState(false);
  const [elapsedSec, setElapsedSec] = useState(170);
  const seenFindingIdsRef = useRef<Set<string>>(new Set(BASE_FINDINGS.map((f) => f.id)));
  const findingsPanelRef = useRef<HTMLDivElement>(null);

  const streaming = scenario === "running";
  const reportComplete = scenario === "complete";
  const stoppedEarly = scenario === "stopped";
  const findingCounts = useMemo(() => countFindings(findings), [findings]);

  useEffect(() => {
    if (!streaming) return;
    const id = window.setInterval(() => setElapsedSec((s) => s + 1), 1000);
    return () => window.clearInterval(id);
  }, [streaming]);

  useEffect(() => {
    for (const f of findings) {
      if (seenFindingIdsRef.current.has(f.id)) continue;
      seenFindingIdsRef.current.add(f.id);
      if (f.severity !== "blocker" && f.severity !== "major") continue;
      showUxFindingDesktopNotification(f);
    }
  }, [findings]);

  const addFinding = useCallback(() => {
    const next = EXTRA_FINDINGS.find((f) => !findings.some((x) => x.id === f.id));
    if (next) setFindings((prev) => [...prev, next]);
  }, [findings]);

  const fireNativeAlert = useCallback(async () => {
    await requestDesktopAlertPermission();
    if (!sendTestDesktopNotification()) {
      showUxFindingDesktopNotification({
        id: "preview-test",
        severity: "blocker",
        category: "navigation",
        description: "New critical issue detected during preview.",
        screen: "Frozen button",
      });
    }
  }, []);

  const scrollToFindings = useCallback(() => {
    setFindingsExpanded(true);
    findingsPanelRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }, []);

  const elapsedLabel = `${Math.floor(elapsedSec / 60)}:${String(elapsedSec % 60).padStart(2, "0")}`;

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-surface text-ink">
      {/* Dev controls */}
      <div className="shrink-0 border-b border-surface-border bg-surface-raised/80 px-4 py-2">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center gap-2">
          <span className="text-[11px] font-semibold text-ink-secondary">UX preview</span>
          <span className="text-[10px] text-ink-muted">— no Studio / device required</span>
          <div className="ml-auto flex flex-wrap items-center gap-1.5">
            {(["running", "stopped", "complete"] as Scenario[]).map((s) => (
              <button
                key={s}
                type="button"
                className={`rounded-full px-2.5 py-1 text-[10px] font-medium capitalize ${
                  scenario === s
                    ? "bg-accent-muted text-accent-hover ring-1 ring-accent/30"
                    : "bg-surface-hover text-ink-muted hover:text-ink-secondary"
                }`}
                onClick={() => {
                  setScenario(s);
                  if (s === "stopped") setFindingsExpanded(true);
                }}
              >
                {s}
              </button>
            ))}
            <button type="button" className="btn-ghost py-1 px-2 text-[10px]" onClick={addFinding}>
              + finding
            </button>
            <button
              type="button"
              className="btn-ghost py-1 px-2 text-[10px]"
              onClick={() => void fireNativeAlert()}
            >
              Native alert
            </button>
            <a href="/" className="btn-ghost py-1 px-2 text-[10px]">
              ← Studio
            </a>
          </div>
        </div>
      </div>

      <CoverageStrip
        planner={streaming ? MOCK_PLANNER : null}
        visitedCount={MOCK_PLANNER.visitedScreens?.length ?? 0}
        knownCount={(MOCK_PLANNER.visitedScreens?.length ?? 0) + (MOCK_PLANNER.unvisitedTargets?.length ?? 0)}
      />

      <div className="shrink-0 flex h-12 items-center gap-3 border-b border-surface-border bg-gradient-to-r from-surface to-surface-raised/40 px-4">
        <div
          className={`flex h-7 w-7 items-center justify-center rounded-lg ${
            streaming ? "bg-accent-muted" : "bg-success-muted"
          }`}
        >
          {streaming ? (
            <Loader2 size={14} className="animate-spin text-accent-hover" />
          ) : (
            <CheckCircle2 size={14} className="text-success-text" />
          )}
        </div>
        <div className="min-w-0 flex-1">
          <p className="truncate text-[12px] font-semibold leading-tight text-ink">
            {streaming ? "Testing App Tester Harness" : reportComplete ? "Test finished" : "Saved test"}
          </p>
          <p className="truncate text-[10px] leading-tight text-ink-muted">
            {streaming
              ? "Re-routing… (4 steps with no new screen)"
              : reportComplete
                ? "Exploration complete with actionable findings."
                : "Interrupted mid-run — partial results below"}
          </p>
        </div>

        <div className="hidden items-center gap-1.5 md:flex">
          <div className="flex items-center gap-1.5 rounded-full bg-surface-raised/80 px-2.5 py-1 ring-1 ring-surface-border">
            <span className="text-[10px] font-medium uppercase tracking-wide text-ink-muted">Score</span>
            <span className="font-mono text-[12px] font-semibold tabular-nums text-danger-text">
              {MOCK_SCORES.overall}
            </span>
          </div>
          <div className="hidden items-center gap-1.5 xl:flex">
            <ScorePill label="Cov" value={MOCK_SCORES.coverage} />
            <ScorePill label="Stab" value={MOCK_SCORES.stability} />
            <ScorePill label="Fric" value={MOCK_SCORES.friction} />
            <ScorePill label="Clar" value={MOCK_SCORES.clarity} />
          </div>
        </div>

        {streaming && (
          <>
            {findingCounts.blocker > 0 && (
              <button
                type="button"
                className="rounded-full bg-danger-muted px-2.5 py-1 text-[10px] font-medium text-danger-text ring-1 ring-danger/30 hover:bg-danger-muted/80"
                onClick={scrollToFindings}
              >
                {findingCounts.blocker} critical
              </button>
            )}
            <span className="rounded-full bg-surface-hover px-2.5 py-1 font-mono text-[10px] tabular-nums text-ink-muted">
              {elapsedLabel}
            </span>
            <button
              type="button"
              className="btn-ghost gap-1 px-2.5 py-1 text-[11px] ring-1 ring-surface-border"
            >
              <Square size={11} />
              Stop
            </button>
          </>
        )}

        {!streaming && (
          <button type="button" className="btn-ghost gap-1 px-2.5 py-1 text-[11px]">
            <RotateCcw size={11} />
            New test
          </button>
        )}

        {reportComplete && (
          <a href="#" className="btn-ghost gap-1 px-2.5 py-1 text-[11px]" onClick={(e) => e.preventDefault()}>
            Full report
            <ExternalLink size={10} />
          </a>
        )}
      </div>

      {stoppedEarly && (
        <UxStoppedSummary
          findings={findings}
          sessionId="ux-preview-session"
          onViewFindings={scrollToFindings}
        />
      )}

      <section className="flex flex-1 min-h-0 items-center justify-center bg-gradient-to-b from-surface to-surface-raised/20 px-4 py-4">
        <MockPhone />
      </section>

      {streaming && (
        <div className="shrink-0 flex items-center gap-2 overflow-x-auto border-t border-surface-border bg-accent-muted/15 px-4 py-1.5">
          <Sparkles size={12} className="shrink-0 text-accent-hover" />
          <div className="flex items-center gap-1.5">
            {["Back not supported on iOS", "Trying circular nav trap", "Recording critic finding"].map(
              (tip) => (
                <span
                  key={tip}
                  className="shrink-0 rounded-full bg-surface-raised/80 px-2 py-0.5 text-[10px] text-ink-secondary ring-1 ring-surface-border"
                >
                  {tip}
                </span>
              ),
            )}
          </div>
        </div>
      )}

      <UxFindingsPanel
        findings={findings}
        expanded={findingsExpanded || stoppedEarly || reportComplete}
        onToggle={() => setFindingsExpanded((v) => !v)}
        streaming={streaming || stoppedEarly || reportComplete}
        panelRef={findingsPanelRef}
      />

      <div className="shrink-0 border-t border-surface-border bg-surface-raised/50 px-4 py-2 text-[10px] text-ink-muted">
        <p>
          <span className="font-medium text-ink-secondary">Tip:</span> run{" "}
          <code className="rounded bg-surface-hover px-1 py-0.5 font-mono">cd web/studio && npm run dev</code>{" "}
          then open <code className="rounded bg-surface-hover px-1 py-0.5 font-mono">/ux-preview</code>
        </p>
      </div>
    </div>
  );
}
