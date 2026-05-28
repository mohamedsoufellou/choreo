import { type RefObject } from "react";
import {
  countFindings,
  dedupeFindings,
  findingsSummaryLabel,
  groupFindingsBySeverity,
} from "@/features/ux/lib/uxFindings";
import type { UxFinding } from "@/shared/types";

function findingDot(severity: string): string {
  switch (severity) {
    case "blocker":
      return "bg-danger";
    case "major":
      return "bg-ink-secondary";
    case "positive":
      return "bg-success";
    default:
      return "bg-ink-faint";
  }
}

function findingLabel(severity: string): { text: string; cls: string } {
  switch (severity) {
    case "blocker":
      return { text: "Critical", cls: "text-danger-text" };
    case "major":
      return { text: "Problem", cls: "text-ink-secondary" };
    case "positive":
      return { text: "Nice touch", cls: "text-success-text" };
    default:
      return { text: "Minor", cls: "text-ink-faint" };
  }
}

interface FindingCardProps {
  finding: UxFinding;
}

function FindingCard({ finding: f }: FindingCardProps) {
  const dot = findingDot(f.severity);
  const label = findingLabel(f.severity);
  return (
    <li className="finding-enter rounded-lg border border-surface-border bg-surface px-3 py-2.5">
      <div className="flex items-start gap-2.5">
        <span className={`mt-[5px] h-1.5 w-1.5 shrink-0 rounded-full ${dot}`} />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1 mb-1">
            <span className={`text-[9px] font-semibold uppercase tracking-wide ${label.cls}`}>
              {label.text}
            </span>
            {f.category && (
              <span className="rounded bg-surface-hover px-1.5 py-px text-[9px] text-ink-muted">
                {f.category}
              </span>
            )}
            {f.screen && (
              <span className="max-w-[120px] truncate rounded bg-surface-hover px-1.5 py-px text-[9px] text-ink-muted">
                {f.screen}
              </span>
            )}
            {f.source === "critic" && (
              <span className="rounded bg-surface-hover px-1 py-px text-[8px] uppercase tracking-wide text-ink-faint">
                auto
              </span>
            )}
          </div>
          <p className="text-[12px] leading-relaxed text-ink-secondary">{f.description}</p>
        </div>
      </div>
    </li>
  );
}

/** Sidebar layout: used during running / report state */
interface SidebarProps {
  findings: UxFinding[];
  streaming?: boolean;
  panelRef?: RefObject<HTMLDivElement>;
}

export function UxFindingsSidebar({ findings, streaming = false, panelRef }: SidebarProps) {
  const unique = dedupeFindings(findings);
  const counts = countFindings(findings);
  const grouped = groupFindingsBySeverity(findings);

  return (
    <div ref={panelRef} className="flex h-full flex-col">
      {/* header */}
      <div className="shrink-0 flex items-center justify-between border-b border-surface-border px-4 py-2.5">
        <span className="text-xs font-semibold text-ink">Findings</span>
        {unique.length > 0 ? (
          <span className="text-[11px] text-ink-muted">{findingsSummaryLabel(counts)}</span>
        ) : streaming ? (
          <span className="text-[11px] text-ink-faint">Watching…</span>
        ) : null}
      </div>

      {/* list */}
      <div className="flex-1 overflow-y-auto px-3 py-3">
        {unique.length === 0 && streaming && (
          <p className="text-[12px] text-ink-faint leading-relaxed px-1">
            Issues, observations, and nice touches will appear here as the bot explores.
          </p>
        )}
        {unique.length > 0 && (
          <ul className="flex flex-col gap-2">
            {grouped.map((f) => (
              <FindingCard key={f.id} finding={f} />
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

/** Bottom-panel accordion: used in report-only / non-active states */
interface PanelProps {
  findings: UxFinding[];
  expanded: boolean;
  onToggle: () => void;
  streaming?: boolean;
  panelRef?: RefObject<HTMLDivElement>;
}

export function UxFindingsPanel({ findings, expanded, onToggle, streaming = false, panelRef }: PanelProps) {
  const unique = dedupeFindings(findings);
  const counts = countFindings(findings);
  const grouped = groupFindingsBySeverity(findings);

  if (!streaming && unique.length === 0) return null;

  return (
    <div ref={panelRef} className="shrink-0 border-t border-surface-border bg-surface">
      <div className="flex items-center justify-between gap-3 px-4 py-2.5">
        <button
          type="button"
          className="flex min-w-0 flex-1 items-center gap-2 text-left text-xs font-semibold text-ink hover:text-ink-secondary transition-colors"
          onClick={onToggle}
        >
          <span>Findings</span>
          {unique.length > 0 ? (
            <span className="font-normal text-ink-muted">{findingsSummaryLabel(counts)}</span>
          ) : (
            <span className="font-normal text-ink-faint">Watching…</span>
          )}
        </button>
        {unique.length > 0 && (
          <button
            type="button"
            className="shrink-0 text-[10px] text-ink-muted hover:text-ink transition-colors"
            onClick={onToggle}
          >
            {expanded ? "Collapse" : "Expand"}
          </button>
        )}
      </div>

      {expanded && unique.length === 0 && streaming && (
        <p className="px-4 pb-3 text-[12px] text-ink-faint">
          Issues and observations will appear here as the bot explores.
        </p>
      )}

      {expanded && unique.length > 0 && (
        <div className="max-h-[260px] overflow-y-auto px-3 pb-3">
          <ul className="grid gap-1.5 sm:grid-cols-2 xl:grid-cols-3">
            {grouped.map((f) => (
              <FindingCard key={f.id} finding={f} />
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
