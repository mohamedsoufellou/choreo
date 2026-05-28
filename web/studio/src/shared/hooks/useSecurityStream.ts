import { useCallback, useEffect, useState } from "react";
import type { SecurityFinding } from "@/shared/types";
import { wsURL } from "@/shared/api/client";

export function useSecurityStream(enabled = true) {
  const [findingsByRequest, setFindingsByRequest] = useState<Record<string, SecurityFinding[]>>({});
  const [countsByRequest, setCountsByRequest] = useState<Record<string, Record<string, number>>>({});
  const [totalFindings, setTotalFindings] = useState(0);
  const [connected, setConnected] = useState(false);

  const clear = useCallback(() => {
    setFindingsByRequest({});
    setCountsByRequest({});
    setTotalFindings(0);
  }, []);

  useEffect(() => {
    if (!enabled) {
      setConnected(false);
      return;
    }

    const ws = new WebSocket(wsURL("/ws/security"));
    ws.onopen = () => setConnected(true);
    ws.onclose = () => setConnected(false);
    ws.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data) as {
          type?: string;
          findings?: SecurityFinding[];
          requestCounts?: Record<string, Record<string, number>>;
          totalFindings?: number;
        };
        if (parsed.type !== "security_batch") return;
        if (parsed.requestCounts) setCountsByRequest(parsed.requestCounts);
        if (typeof parsed.totalFindings === "number") setTotalFindings(parsed.totalFindings);
        if (parsed.findings?.length) {
          setFindingsByRequest((prev) => {
            const next = { ...prev };
            for (const f of parsed.findings!) {
              const list = next[f.requestId] ? [...next[f.requestId]] : [];
              if (!list.some((x) => x.id === f.id)) list.push(f);
              next[f.requestId] = list;
            }
            return next;
          });
        }
      } catch {
        // ignore
      }
    };
    return () => ws.close();
  }, [enabled]);

  return { findingsByRequest, countsByRequest, totalFindings, connected, clear };
}

export function highestSeverity(counts?: Record<string, number>): string | null {
  if (!counts) return null;
  for (const sev of ["critical", "high", "medium", "low", "info"]) {
    if ((counts[sev] ?? 0) > 0) return sev;
  }
  return null;
}

export function severityClass(severity: string | null) {
  switch (severity) {
    case "critical":
    case "high":
      return "text-danger-text bg-danger-muted";
    case "medium":
      return "text-warning-text bg-warning-muted";
    case "low":
      return "text-accent-hover bg-accent-muted";
    default:
      return "text-ink-muted bg-surface-hover";
  }
}
