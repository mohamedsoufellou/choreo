import { ExternalLink, Save } from "lucide-react";
import { countFindings, findingsSummaryLabel } from "@/features/ux/lib/uxFindings";
import type { UxFinding } from "@/shared/types";

interface Props {
  findings: UxFinding[];
  sessionId?: string | null;
  summary?: string | null;
  onViewFindings?: () => void;
}

export function UxStoppedSummary({ findings, sessionId, summary, onViewFindings }: Props) {
  const counts = countFindings(findings);
  if (counts.total === 0 && !summary) return null;

  return (
    <div className="shrink-0 border-b border-accent/25 bg-gradient-to-r from-accent-muted/40 to-surface px-4 py-3">
      <div className="mx-auto flex max-w-5xl flex-wrap items-start gap-3">
        <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-accent/15">
          <Save size={15} className="text-accent-hover" />
        </div>
        <div className="min-w-0 flex-1">
          <p className="text-[12px] font-semibold text-ink">Stopped — results saved</p>
          {summary ? (
            <p className="mt-1 text-[12px] leading-relaxed text-ink-secondary">{summary}</p>
          ) : (
            <p className="text-[11px] text-ink-muted">
              {findingsSummaryLabel(counts)} · you can review everything below or start a new test
            </p>
          )}
        </div>
        {onViewFindings && (
          <button type="button" className="btn-ghost py-1 px-2.5 text-[11px]" onClick={onViewFindings}>
            View findings
          </button>
        )}
        {sessionId && (
          <a
            href={`/ux-reports/${sessionId}.html`}
            target="_blank"
            rel="noreferrer"
            className="btn-ghost py-1 px-2.5 text-[11px] gap-1"
          >
            Open report
            <ExternalLink size={10} />
          </a>
        )}
      </div>
    </div>
  );
}
