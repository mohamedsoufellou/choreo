import type { UxFinding } from "@/shared/types";

const SEVERITY_ORDER: Record<UxFinding["severity"], number> = {
  blocker: 0,
  major: 1,
  minor: 2,
  positive: 3,
};

export interface UxFindingCounts {
  blocker: number;
  major: number;
  minor: number;
  positive: number;
  total: number;
}

/** Dedupe by id, newest last in source order. */
export function dedupeFindings(findings: UxFinding[]): UxFinding[] {
  const seen = new Set<string>();
  const out: UxFinding[] = [];
  for (const f of findings) {
    if (seen.has(f.id)) continue;
    seen.add(f.id);
    out.push(f);
  }
  return out;
}

export function countFindings(findings: UxFinding[]): UxFindingCounts {
  const unique = dedupeFindings(findings);
  const counts: UxFindingCounts = { blocker: 0, major: 0, minor: 0, positive: 0, total: unique.length };
  for (const f of unique) {
    counts[f.severity] += 1;
  }
  return counts;
}

export function groupFindingsBySeverity(findings: UxFinding[]): UxFinding[] {
  return [...dedupeFindings(findings)].sort((a, b) => {
    const sa = SEVERITY_ORDER[a.severity] ?? 99;
    const sb = SEVERITY_ORDER[b.severity] ?? 99;
    if (sa !== sb) return sa - sb;
    return a.category.localeCompare(b.category);
  });
}

export function findingsSummaryLabel(counts: UxFindingCounts): string {
  const parts: string[] = [];
  if (counts.blocker > 0) parts.push(`${counts.blocker} critical`);
  if (counts.major > 0) parts.push(`${counts.major} problem${counts.major === 1 ? "" : "s"}`);
  if (counts.minor > 0) parts.push(`${counts.minor} minor`);
  if (counts.positive > 0) parts.push(`${counts.positive} positive`);
  return parts.length > 0 ? parts.join(" · ") : "No issues yet";
}
