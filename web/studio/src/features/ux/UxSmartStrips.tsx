import { Compass, Gauge, MapPin, Sparkles, Target } from "lucide-react";
import type { UxPlannerStatus } from "@/shared/types";

interface CoverageStripProps {
  planner: UxPlannerStatus | null;
  visitedCount: number;
  knownCount: number;
}

/**
 * Compact progress strip that shows how much of the app the bot has covered
 * and where it's planning to go next. Keeps the user oriented during a run.
 */
export function CoverageStrip({ planner, visitedCount, knownCount }: CoverageStripProps) {
  if (!planner && visitedCount === 0) return null;

  const coverage =
    planner?.coveragePct ?? (knownCount > 0 ? Math.round((visitedCount / knownCount) * 100) : 0);
  const targets = planner?.unvisitedTargets ?? [];
  const noProgress = planner?.noNewScreenSteps ?? 0;
  const saturated = !!planner?.saturated;

  return (
    <div className="shrink-0 border-b border-surface-border bg-surface-raised/40 px-4 py-1.5">
      <div className="mx-auto flex max-w-5xl items-center gap-3">
        <div className="flex items-center gap-1.5 text-[10px] font-medium uppercase tracking-wide text-ink-muted">
          <Gauge size={11} />
          Coverage
        </div>
        <div className="flex items-center gap-2 min-w-[140px]">
          <div className="relative h-1.5 w-24 overflow-hidden rounded-full bg-surface-hover">
            <div
              className={`absolute inset-y-0 left-0 rounded-full transition-all duration-500 ${
                saturated ? "bg-success" : coverage >= 50 ? "bg-accent" : "bg-warning"
              }`}
              style={{ width: `${Math.min(100, coverage)}%` }}
            />
          </div>
          <span className="font-mono text-[11px] tabular-nums text-ink">{coverage}%</span>
          {knownCount > 0 && (
            <span className="text-[10px] text-ink-muted">
              {visitedCount}/{knownCount}
            </span>
          )}
        </div>
        {saturated ? (
          <div className="flex items-center gap-1 text-[11px] text-success-text">
            <Sparkles size={11} />
            Saturated — wrapping up
          </div>
        ) : noProgress >= 4 ? (
          <div className="flex items-center gap-1 text-[11px] text-warning-text">
            <Compass size={11} />
            Re-routing… ({noProgress} steps with no new screen)
          </div>
        ) : targets.length > 0 ? (
          <div className="flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden">
            <Target size={11} className="shrink-0 text-accent-hover" />
            <span className="text-[10px] uppercase tracking-wide text-ink-muted">Next</span>
            <div className="flex items-center gap-1 min-w-0 overflow-hidden">
              {targets.slice(0, 3).map((t) => (
                <span
                  key={t.screen}
                  className="shrink-0 rounded-full bg-surface-hover px-2 py-0.5 text-[11px] text-ink-secondary ring-1 ring-surface-border"
                  title={t.from ? `from ${t.from} via ${t.via ?? "?"}` : undefined}
                >
                  {t.screen}
                </span>
              ))}
            </div>
          </div>
        ) : (
          <div className="flex items-center gap-1 text-[11px] text-ink-muted">
            <MapPin size={11} />
            Mapping the app…
          </div>
        )}
      </div>
    </div>
  );
}
