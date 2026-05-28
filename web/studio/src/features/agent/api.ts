import { json } from "@/shared/api/client";
import { postSSEStream, readSSEStream } from "@/shared/api/sse";
import type { AgentChatRequest, AgentStreamEvent, AgentUsageResponse } from "@/shared/types";

export function fetchAgentUsage(): Promise<AgentUsageResponse> {
  return json<AgentUsageResponse>("/api/agent/usage");
}

export function clearAgentUsageHistory(): Promise<void> {
  return json("/api/agent/usage", { method: "DELETE" });
}

export async function* streamAgentChat(
  body: AgentChatRequest,
  signal?: AbortSignal,
): AsyncGenerator<AgentStreamEvent> {
  const res = await postSSEStream("/api/agent/chat", body, signal);
  for await (const event of readSSEStream<AgentStreamEvent>(res)) {
    yield event as AgentStreamEvent;
  }
}

export function confirmAgentRun(id: string, approved: boolean): Promise<void> {
  return json("/api/agent/confirm", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id, approved }),
  });
}
