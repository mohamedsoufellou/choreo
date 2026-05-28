import { json } from "@/shared/api/client";
import { postSSEStream, readSSEStream } from "@/shared/api/sse";
import type { UxExploreRequest, UxReport, UxReportSummary, UxStreamEvent } from "@/shared/types";

export async function* streamUxExplore(
  body: UxExploreRequest,
  signal?: AbortSignal,
): AsyncGenerator<UxStreamEvent> {
  const res = await postSSEStream("/api/ux/explore", body, signal);
  for await (const event of readSSEStream<UxStreamEvent>(res)) {
    yield event as UxStreamEvent;
  }
}

export function answerUxAsk(
  id: string,
  body: { approved?: boolean; choiceId?: string; text?: string },
): Promise<void> {
  return json("/api/ux/answer", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id, approved: body.approved ?? true, ...body }),
  });
}

export function stopUxExplore(): Promise<void> {
  return json("/api/ux/stop", { method: "POST" });
}

export function steerUxExplore(message: string): Promise<void> {
  return json("/api/ux/steer", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ message }),
  });
}

export function fetchUxReports(): Promise<{ reports: UxReportSummary[] }> {
  return json<{ reports: UxReportSummary[] }>("/api/ux/reports").then((v) => v ?? { reports: [] });
}

export function fetchUxReport(sessionId: string): Promise<UxReport> {
  return json(`/api/ux/reports?id=${encodeURIComponent(sessionId)}`);
}
