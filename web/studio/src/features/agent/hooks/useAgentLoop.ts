import { useCallback, useMemo, useRef, useState } from "react";
import { confirmAgentRun, streamAgentChat } from "@/features/agent/api";
import {
  applyLiveAgentUsage,
  resetLiveAgentUsage,
  setAgentStreaming,
} from "@/features/agent/lib/agentUsageLive";
import { toolLabel } from "@/features/agent/lib/agentActivity";
import type { AgentChatMessage, AgentChatRequest, AgentLoopCallbacks, AgentMessage } from "@/shared/types";

export function useAgentLoop() {
  const [messages, setMessages] = useState<AgentChatMessage[]>([]);
  const [streaming, setStreaming] = useState(false);
  const [error, setError] = useState("");
  const abortRef = useRef<AbortController | null>(null);
  const messagesRef = useRef<AgentChatMessage[]>([]);

  const updateAssistant = useCallback((updater: (msg: AgentChatMessage) => AgentChatMessage) => {
    setMessages((prev) => {
      const next = [...prev];
      const idx = next.length - 1;
      if (idx >= 0 && next[idx].role === "assistant") {
        next[idx] = updater(next[idx]);
      }
      messagesRef.current = next;
      return next;
    });
  }, []);

  const send = useCallback(
    async (
      userText: string,
      context: AgentChatRequest["context"],
      callbacks?: AgentLoopCallbacks,
      turbo = false,
    ) => {
      const trimmed = userText.trim();
      if (!trimmed || streaming) return;

      setError("");
      const userMsg: AgentChatMessage = { role: "user", content: trimmed };
      const apiMessages: AgentMessage[] = [
        ...messagesRef.current
          .filter((m) => m.role === "user" || (m.role === "assistant" && m.content.trim()))
          .map((m) => ({ role: m.role, content: m.content })),
        { role: "user", content: trimmed },
      ];

      const assistantMsg: AgentChatMessage = {
        role: "assistant",
        content: "",
        tools: [],
        fileActions: [],
        recordedSteps: [],
        liveStatus: "Sending…",
      };
      const nextMessages = [...messagesRef.current, userMsg, assistantMsg];
      messagesRef.current = nextMessages;
      setMessages(nextMessages);
      setStreaming(true);
      setAgentStreaming(true);
      resetLiveAgentUsage();

      abortRef.current?.abort();
      const controller = new AbortController();
      abortRef.current = controller;

      try {
        for await (const ev of streamAgentChat(
          { messages: apiMessages, context, turbo },
          controller.signal,
        )) {
          switch (ev.type) {
            case "status":
              updateAssistant((m) => ({ ...m, liveStatus: ev.message }));
              break;
            case "text":
              updateAssistant((m) => ({
                ...m,
                content: m.content + ev.text,
                liveStatus: m.tools?.some((t) => t.status === "running") ? m.liveStatus : "Writing response…",
              }));
              break;
            case "tool_start":
              updateAssistant((m) => ({
                ...m,
                liveStatus: toolLabel({ name: ev.name, input: ev.input }),
                tools: [
                  ...(m.tools ?? []),
                  {
                    name: ev.name,
                    status: "running",
                    input: ev.input,
                  },
                ],
              }));
              break;
            case "tool_result":
              updateAssistant((m) => {
                const tools = [...(m.tools ?? [])];
                for (let i = tools.length - 1; i >= 0; i--) {
                  if (tools[i].name === ev.name && tools[i].status === "running") {
                    tools[i] = {
                      ...tools[i],
                      status: (ev.result as { error?: string })?.error ? "error" : "done",
                      result: ev.result,
                    };
                    break;
                  }
                }
                return {
                  ...m,
                  tools,
                  liveStatus: "Thinking…",
                };
              });
              if (ev.name === "write_flow" || ev.name === "create_flow") {
                callbacks?.onFlowsChanged?.();
              }
              break;
            case "file_open":
              updateAssistant((m) => ({
                ...m,
                liveStatus: `Opened ${ev.path.split("/").pop() ?? ev.path} in editor`,
                fileActions: [...(m.fileActions ?? []), ev.path],
              }));
              callbacks?.onFileOpen?.(ev.path);
              callbacks?.onFlowsChanged?.();
              break;
            case "flow_created":
              callbacks?.onFlowsChanged?.();
              break;
            case "confirm_run":
              updateAssistant((m) => ({
                ...m,
                liveStatus: `Waiting for you to approve running ${ev.flow.split("/").pop() ?? ev.flow}`,
                pendingConfirm: { id: ev.id, flow: ev.flow, summary: ev.summary },
              }));
              break;
            case "run_started":
              updateAssistant((m) => ({
                ...m,
                liveStatus: `Running ${ev.flow.split("/").pop() ?? ev.flow} on device…`,
                pendingConfirm: undefined,
              }));
              callbacks?.onRunStarted?.();
              break;
            case "step_recorded":
              updateAssistant((m) => ({
                ...m,
                liveStatus: ev.desc ? `Recorded: ${ev.desc}` : "Recorded step",
                recordedSteps: [...(m.recordedSteps ?? []), { yaml: ev.yaml, desc: ev.desc }],
              }));
              break;
            case "llm_usage":
              if (ev.step && ev.sessionTotals) {
                applyLiveAgentUsage(ev.step, ev.sessionTotals);
              }
              break;
            case "error":
              setError(ev.message);
              updateAssistant((m) => ({ ...m, liveStatus: undefined }));
              break;
            case "done":
              updateAssistant((m) => ({ ...m, liveStatus: undefined }));
              break;
          }
        }
      } catch (e) {
        if (controller.signal.aborted) return;
        const msg = e instanceof Error ? e.message : "Agent request failed";
        setError(msg);
        setMessages((prev) => prev.slice(0, -1));
        messagesRef.current = messagesRef.current.slice(0, -1);
      } finally {
        updateAssistant((m) => ({ ...m, liveStatus: undefined, pendingConfirm: undefined }));
        setStreaming(false);
        setAgentStreaming(false);
        abortRef.current = null;
      }
    },
    [streaming, updateAssistant],
  );

  const confirmRun = useCallback(
    async (id: string, approved: boolean) => {
      updateAssistant((m) => ({
        ...m,
        pendingConfirm: undefined,
        liveStatus: approved ? "Starting run on device…" : "Run skipped",
      }));
      await confirmAgentRun(id, approved);
    },
    [updateAssistant],
  );

  const clear = useCallback(() => {
    abortRef.current?.abort();
    messagesRef.current = [];
    setMessages([]);
    setError("");
    setStreaming(false);
  }, []);

  const stop = useCallback(() => {
    abortRef.current?.abort();
    setStreaming(false);
    setAgentStreaming(false);
  }, []);

  const liveStatus = useMemo(() => {
    if (!streaming) return undefined;
    const last = messages[messages.length - 1];
    return last?.role === "assistant" ? last.liveStatus : undefined;
  }, [messages, streaming]);

  return { messages, streaming, liveStatus, error, send, confirmRun, clear, stop };
}
