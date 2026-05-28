import { describe, expect, it } from "vitest";
import { normalizeStreamEvent, parseSSEBuffer } from "./sse";

describe("normalizeStreamEvent", () => {
  it("returns typed events unchanged", () => {
    const event = { type: "status", message: "ok" };
    expect(normalizeStreamEvent(event)).toEqual(event);
  });

  it("wraps bare text payloads", () => {
    expect(normalizeStreamEvent({ text: "hello" })).toEqual({ type: "text", text: "hello" });
  });

  it("returns null for empty payloads", () => {
    expect(normalizeStreamEvent({})).toBeNull();
  });
});

describe("parseSSEBuffer", () => {
  it("parses complete SSE blocks and keeps partial buffer", () => {
    const events: Array<{ type?: string; text?: string; message?: string }> = [];
    const remaining = parseSSEBuffer('data: {"type":"status","message":"starting"}\n\npartial', (event) =>
      events.push(event),
    );

    expect(events).toEqual([{ type: "status", message: "starting" }]);
    expect(remaining).toBe("partial");
  });

  it("stops when [DONE] is received", () => {
    const events: unknown[] = [];
    const remaining = parseSSEBuffer("data: [DONE]\n\nignored", (event) => events.push(event));
    expect(events).toHaveLength(0);
    expect(remaining).toBe("");
  });
});
