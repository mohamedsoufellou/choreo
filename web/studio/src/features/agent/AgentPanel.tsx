import { Bot, Loader2, Send, Square, Trash2, Zap } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { fetchFileContent, fetchFlows } from "@/features/flows/api";
import { useAgentLoop } from "@/features/agent/hooks/useAgentLoop";
import { loadTurboEnabled, saveTurboEnabled } from "@/features/ux/lib/turboSettings";
import type {
  PlatformInfo,
  StudioEvent,
  StudioSettings,
  UxExploreRequest,
  ValidationError,
} from "@/shared/types";
import { detectBugHuntIntent, bugHuntMission } from "@/features/agent/lib/uxBugHuntIntent";
import { AgentActivityTimeline } from "./AgentActivityTimeline";

interface Props {
  settings: StudioSettings | null;
  activeFile: string | null;
  fileContent: string;
  validationErrors: ValidationError[];
  events: StudioEvent[];
  platformInfo: PlatformInfo | null;
  attached: boolean;
  running: boolean;
  appId: string;
  onFileOpen: (path: string, content: string) => void;
  onRunStarted: () => void;
  onFlowsChanged: () => void;
  onOpenSettings: () => void;
  onLaunchUxTest?: (req: UxExploreRequest) => void;
}

const EXAMPLE_PROMPTS = [
  "What's on screen right now?",
  "Explore the app and create a login smoke test",
  "Walk through checkout and write a flow from what you did",
];

function extractYamlBlock(text: string): string | null {
  const match = text.match(/```(?:yaml|yml)?\s*\n([\s\S]*?)```/i);
  return match ? match[1].trimEnd() : null;
}

function useElapsed(active: boolean) {
  const [seconds, setSeconds] = useState(0);
  const startRef = useRef<number | null>(null);

  useEffect(() => {
    if (!active) {
      startRef.current = null;
      setSeconds(0);
      return;
    }
    startRef.current = Date.now();
    const id = window.setInterval(() => {
      if (startRef.current) {
        setSeconds(Math.floor((Date.now() - startRef.current) / 1000));
      }
    }, 1000);
    return () => window.clearInterval(id);
  }, [active]);

  return seconds;
}

export function AgentPanel({
  settings,
  activeFile,
  fileContent,
  validationErrors,
  events,
  platformInfo,
  attached,
  running,
  appId,
  onFileOpen,
  onRunStarted,
  onFlowsChanged,
  onOpenSettings,
  onLaunchUxTest,
}: Props) {
  const [input, setInput] = useState("");
  const [flows, setFlows] = useState<string[]>([]);
  const [turbo, setTurbo] = useState(loadTurboEnabled);
  const bottomRef = useRef<HTMLDivElement>(null);
  const { messages, streaming, liveStatus, error, send, confirmRun, clear, stop } = useAgentLoop();
  const elapsed = useElapsed(streaming);

  useEffect(() => {
    fetchFlows()
      .then((resp) => setFlows(resp.flows.map((f) => f.path)))
      .catch(() => {});
  }, []);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }, [messages, streaming, liveStatus]);

  const recentEvents = useMemo(
    () =>
      events
        .filter((e) => ["step", "flow", "error", "report", "run_start", "run_end"].includes(e.type))
        .slice(-20),
    [events],
  );

  const handleSend = (text?: string) => {
    const msg = (text ?? input).trim();
    if (!msg || streaming) return;
    setInput("");
    void send(
      msg,
      {
        activeFile: activeFile ?? undefined,
        fileContent: validationErrors.length > 0 ? fileContent || undefined : undefined,
        validationErrors: validationErrors.length > 0 ? validationErrors : undefined,
        recentEvents: recentEvents.slice(-5),
        flows: flows.length > 0 ? flows : undefined,
        platformInfo: platformInfo ?? undefined,
        appId: appId || undefined,
        attached,
        running,
        currentTask: msg,
      },
      {
        onFileOpen: async (path) => {
          try {
            const file = await fetchFileContent(path);
            onFileOpen(path, file.content);
          } catch {
            onFileOpen(path, "");
          }
          onFlowsChanged();
        },
        onRunStarted,
        onFlowsChanged,
      },
      turbo,
    );
  };

  const toggleTurbo = () => {
    const next = !turbo;
    setTurbo(next);
    saveTurboEnabled(next);
  };

  const canSend = settings?.hasApiKey && !streaming;
  const pendingConfirm = messages.find((m) => m.pendingConfirm)?.pendingConfirm;
  const bugHandoffMission = detectBugHuntIntent(input) ? bugHuntMission(input) : null;

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-surface-border px-3">
        <div className="flex min-w-0 items-center gap-2">
          <Bot size={14} className="shrink-0 text-accent-hover" />
          <span className="section-label shrink-0">Agent</span>
          {turbo && (
            <span className="inline-flex items-center gap-1 rounded-full bg-accent-muted px-1.5 py-0.5 text-[9px] font-semibold uppercase tracking-wide text-accent-hover ring-1 ring-accent/25">
              <Zap size={9} />
              Turbo
            </span>
          )}
          {streaming && (
            <span className="truncate text-[10px] text-ink-muted">
              {liveStatus ?? "Working…"}
              {elapsed > 0 ? ` · ${elapsed}s` : ""}
            </span>
          )}
        </div>
        <button
          className="btn-icon"
          data-tooltip="Clear chat"
          onClick={clear}
          disabled={messages.length === 0 && !error}
        >
          <Trash2 size={12} />
        </button>
      </div>

      {streaming && liveStatus && (
        <div className="shrink-0 border-b border-accent/20 bg-accent-muted px-3 py-2">
          <div className="flex items-center gap-2 text-[11px] text-accent-hover">
            <Loader2 size={12} className="animate-spin shrink-0" />
            <span className="min-w-0 flex-1 truncate">{liveStatus}</span>
            {elapsed > 0 && <span className="shrink-0 tabular-nums text-ink-muted">{elapsed}s</span>}
          </div>
        </div>
      )}

      <div className="flex-1 min-h-0 overflow-y-auto px-3 py-2 space-y-2">
        {!settings?.hasApiKey ? (
          <div className="rounded-lg border border-surface-border bg-surface-raised px-3 py-3 text-[12px] text-ink-muted">
            Configure your LLM API key in{" "}
            <button className="text-accent-hover hover:underline" onClick={onOpenSettings}>
              Settings
            </button>{" "}
            to use the agent.
          </div>
        ) : messages.length === 0 ? (
          <div className="space-y-2 pt-1">
            <p className="px-1 text-[12px] text-ink-muted">
              Uses your API key only when you send a message — not on captured requests.
            </p>
            <p className="px-1 text-[11px] text-ink-muted">
              Tell me what to build — I'll explore the app on device, record steps, write flows, and run tests
              (with your approval).
            </p>
            <div className="flex flex-col gap-1.5">
              {EXAMPLE_PROMPTS.map((prompt) => (
                <button
                  key={prompt}
                  className="rounded-lg border border-surface-border bg-surface-raised px-2.5 py-2 text-left text-[11px] text-ink-muted transition-colors hover:border-accent/30 hover:text-ink-secondary"
                  onClick={() => handleSend(prompt)}
                  disabled={!canSend}
                >
                  {prompt}
                </button>
              ))}
            </div>
          </div>
        ) : (
          messages.map((msg, i) => {
            const yamlFallback =
              msg.role === "assistant" && !streaming ? extractYamlBlock(msg.content) : null;
            const isActiveAssistant = msg.role === "assistant" && streaming && i === messages.length - 1;
            return (
              <div key={i} className={msg.role === "user" ? "ml-4" : "mr-1"}>
                {msg.role === "user" ? (
                  <div className="rounded-lg bg-accent-muted px-2.5 py-2 text-[12px] leading-5 text-ink whitespace-pre-wrap ring-1 ring-accent/15">
                    {msg.content}
                  </div>
                ) : (
                  <div className="space-y-1.5">
                    <AgentActivityTimeline message={msg} active={isActiveAssistant} />

                    {msg.pendingConfirm && (
                      <div className="rounded-lg border border-warning/30 bg-warning-muted px-2.5 py-2.5 text-[12px]">
                        <p className="text-warning-text mb-2">
                          {msg.pendingConfirm.summary ?? `Run ${msg.pendingConfirm.flow.split("/").pop()}?`}
                        </p>
                        <div className="flex gap-2">
                          <button
                            className="btn-primary py-1 px-2.5 text-[11px]"
                            onClick={() => void confirmRun(msg.pendingConfirm!.id, true)}
                          >
                            Run
                          </button>
                          <button
                            className="btn-ghost py-1 px-2.5 text-[11px]"
                            onClick={() => void confirmRun(msg.pendingConfirm!.id, false)}
                          >
                            Skip
                          </button>
                        </div>
                      </div>
                    )}

                    {msg.content && (
                      <div className="rounded-lg bg-surface-raised px-2.5 py-2 text-[12px] leading-5 text-ink-secondary whitespace-pre-wrap ring-1 ring-surface-border">
                        {msg.content}
                        {yamlFallback && i === messages.length - 1 && (
                          <p className="mt-2 text-[10px] text-ink-muted">
                            Tip: the agent now writes files directly via tools.
                          </p>
                        )}
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })
        )}

        {error && (
          <div className="rounded-lg border border-danger/30 bg-danger-muted px-2.5 py-2 text-[12px] text-danger-text">
            {error}
          </div>
        )}
        <div ref={bottomRef} />
      </div>

      <div className="shrink-0 border-t border-surface-border p-2">
        {bugHandoffMission && attached && onLaunchUxTest && (
          <div className="mb-2 rounded-lg border border-accent/30 bg-accent-muted/40 px-2.5 py-2">
            <p className="text-[11px] font-medium text-ink">Want a structured bug report?</p>
            <p className="mt-0.5 text-[10px] text-ink-muted">
              App tester runs a deep review with saved findings — better than chat for QA.
            </p>
            <button
              type="button"
              className="btn-primary mt-2 w-full py-1.5 text-[11px]"
              onClick={() =>
                onLaunchUxTest({
                  mode: "deep_review",
                  mission: bugHandoffMission,
                })
              }
            >
              Run in App tester
            </button>
          </div>
        )}
        <div className="mb-2 flex items-center justify-between gap-2">
          <button
            type="button"
            role="switch"
            aria-checked={turbo}
            onClick={toggleTurbo}
            className={`inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-[10px] font-medium transition-colors ${
              turbo
                ? "bg-accent-muted text-accent-hover ring-1 ring-accent/30"
                : "bg-surface-hover text-ink-muted hover:text-ink-secondary"
            }`}
            title="Faster tool calls and shorter responses — best with a flash model"
          >
            <Zap size={11} />
            Turbo
          </button>
          {turbo && <span className="text-[10px] text-ink-muted">Flash model recommended</span>}
        </div>
        <div className="flex items-end gap-2">
          <textarea
            className="input min-h-[72px] flex-1 resize-none text-[12px] leading-5"
            placeholder={settings?.hasApiKey ? "Tell the agent what to do…" : "Configure API key in Settings"}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            disabled={!settings?.hasApiKey || !!pendingConfirm}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                if (canSend && input.trim()) handleSend();
              }
            }}
          />
          {streaming ? (
            <button className="btn-ghost py-2 px-2.5" onClick={stop} title="Stop">
              <Square size={14} />
            </button>
          ) : (
            <button
              className="btn-primary py-2 px-2.5"
              onClick={() => handleSend()}
              disabled={!canSend || !input.trim()}
              title="Send"
            >
              <Send size={14} />
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
