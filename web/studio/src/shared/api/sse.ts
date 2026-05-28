type StreamEvent = { type?: string; text?: string };

/** Normalize SSE JSON payloads that may omit `type` but include `text`. */
export function normalizeStreamEvent<T extends StreamEvent>(
  parsed: T,
): T | { type: "text"; text: string } | null {
  if (parsed.type) return parsed;
  if ("text" in parsed && typeof parsed.text === "string") {
    return { type: "text", text: parsed.text };
  }
  return null;
}

/** Parse complete SSE blocks from a buffer and invoke the handler for each event. */
export function parseSSEBuffer<T extends StreamEvent>(
  buffer: string,
  onEvent: (event: T | { type: "text"; text: string }) => void,
): string {
  const parts = buffer.split("\n\n");
  const remaining = parts.pop() ?? "";

  for (const part of parts) {
    for (const line of part.split("\n")) {
      if (!line.startsWith("data: ")) continue;
      const payload = line.slice(6);
      if (payload === "[DONE]") return "";

      try {
        const parsed = JSON.parse(payload) as T;
        const event = normalizeStreamEvent(parsed);
        if (event) onEvent(event);
      } catch {
        // ignore malformed chunks
      }
    }
  }

  return remaining;
}

export async function postSSEStream(url: string, body: unknown, signal?: AbortSignal): Promise<Response> {
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal,
  });

  if (!res.ok) {
    let message = res.statusText;
    try {
      const err = await res.json();
      message = err.error ?? message;
    } catch {
      // ignore
    }
    throw new Error(message);
  }

  return res;
}

export async function* readSSEStream<T extends StreamEvent>(
  res: Response,
): AsyncGenerator<T | { type: "text"; text: string }> {
  const reader = res.body?.getReader();
  if (!reader) throw new Error("No response body");

  const decoder = new TextDecoder();
  let buffer = "";
  const pending: Array<T | { type: "text"; text: string }> = [];

  while (true) {
    while (pending.length > 0) {
      yield pending.shift()!;
    }

    const { done, value } = await reader.read();
    if (done) break;

    buffer += decoder.decode(value, { stream: true });
    buffer = parseSSEBuffer<T>(buffer, (event) => {
      pending.push(event);
    });
  }

  while (pending.length > 0) {
    yield pending.shift()!;
  }
}
