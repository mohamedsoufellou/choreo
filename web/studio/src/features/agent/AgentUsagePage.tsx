import { ArrowLeft, Coins, RefreshCw, Trash2 } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { clearAgentUsageHistory, fetchAgentUsage } from "@/features/agent/api";
import {
  formatDuration,
  formatTime,
  formatTokens,
  formatUsd,
  getLiveAgentUsage,
  isAgentStreaming,
  subscribeLiveAgentUsage,
} from "@/features/agent/lib/agentUsageLive";
import type {
  AgentLLMUsageSession,
  AgentLLMUsageStep,
  AgentLLMUsageTotals,
  AgentUsageResponse,
  StudioSettings,
} from "@/shared/types";

interface Props {
  open: boolean;
  onClose: () => void;
  settings: StudioSettings | null;
}

function TotalsCard({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div className="rounded-lg border border-surface-border bg-surface-raised px-3 py-2.5">
      <div className="text-[10px] uppercase tracking-wide text-ink-muted">{label}</div>
      <div className="mt-1 text-[18px] font-semibold tabular-nums text-ink">{value}</div>
      {sub && <div className="mt-0.5 text-[10px] text-ink-muted">{sub}</div>}
    </div>
  );
}

function TotalsGrid({ totals, title }: { totals: AgentLLMUsageTotals; title?: string }) {
  return (
    <div>
      {title && <h3 className="mb-2 text-[12px] font-medium text-ink-secondary">{title}</h3>}
      <div className="grid grid-cols-2 gap-2 md:grid-cols-3 xl:grid-cols-6">
        <TotalsCard label="Input tokens" value={formatTokens(totals.inputTokens)} />
        <TotalsCard label="Output tokens" value={formatTokens(totals.outputTokens)} />
        <TotalsCard label="Cache read" value={formatTokens(totals.cacheReadInputTokens)} />
        <TotalsCard label="Cache write" value={formatTokens(totals.cacheCreationInputTokens)} />
        <TotalsCard label="LLM calls" value={String(totals.requestCount)} />
        <TotalsCard label="Est. cost" value={formatUsd(totals.estimatedCostUsd)} sub="USD (approx)" />
      </div>
    </div>
  );
}

function StepsTable({ steps, emptyLabel }: { steps: AgentLLMUsageStep[]; emptyLabel: string }) {
  if (steps.length === 0) {
    return <p className="px-1 py-6 text-center text-[12px] text-ink-muted">{emptyLabel}</p>;
  }
  return (
    <div className="overflow-x-auto rounded-lg border border-surface-border">
      <table className="min-w-full text-left text-[11px]">
        <thead className="bg-surface-raised text-ink-muted">
          <tr>
            <th className="px-2.5 py-2 font-medium">#</th>
            <th className="px-2.5 py-2 font-medium">Time</th>
            <th className="px-2.5 py-2 font-medium">In</th>
            <th className="px-2.5 py-2 font-medium">Out</th>
            <th className="px-2.5 py-2 font-medium">Cache R/W</th>
            <th className="px-2.5 py-2 font-medium">Cost</th>
            <th className="px-2.5 py-2 font-medium">Latency</th>
          </tr>
        </thead>
        <tbody>
          {steps.map((step, i) => (
            <tr key={`${step.at}-${step.iteration}-${i}`} className="border-t border-surface-border/70">
              <td className="px-2.5 py-2 tabular-nums text-ink-muted">{step.iteration}</td>
              <td className="px-2.5 py-2 text-ink-secondary whitespace-nowrap">{formatTime(step.at)}</td>
              <td className="px-2.5 py-2 tabular-nums">{formatTokens(step.inputTokens)}</td>
              <td className="px-2.5 py-2 tabular-nums">{formatTokens(step.outputTokens)}</td>
              <td className="px-2.5 py-2 tabular-nums text-ink-muted">
                {formatTokens(step.cacheReadInputTokens ?? 0)} /{" "}
                {formatTokens(step.cacheCreationInputTokens ?? 0)}
              </td>
              <td className="px-2.5 py-2 tabular-nums">
                {formatUsd(step.reportedCostUsd ?? step.estimatedCostUsd)}
                {step.reportedCostUsd != null && step.reportedCostUsd > 0 && (
                  <span className="ml-1 text-[10px] text-ink-muted">reported</span>
                )}
              </td>
              <td className="px-2.5 py-2 tabular-nums text-ink-muted">{formatDuration(step.durationMs)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function SessionBlock({ session, defaultOpen }: { session: AgentLLMUsageSession; defaultOpen?: boolean }) {
  const [open, setOpen] = useState(defaultOpen ?? false);
  return (
    <div className="rounded-lg border border-surface-border bg-surface/40">
      <button
        className="flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left"
        onClick={() => setOpen((v) => !v)}
      >
        <div className="min-w-0">
          <div className="truncate text-[12px] font-medium text-ink">
            {session.model} · {session.provider}
          </div>
          <div className="text-[10px] text-ink-muted">
            {formatTime(session.startedAt)}
            {session.endedAt ? ` → ${formatTime(session.endedAt)}` : " · in progress"}
          </div>
        </div>
        <div className="shrink-0 text-right text-[11px] tabular-nums text-ink-secondary">
          <div>{formatTokens(session.totals.inputTokens + session.totals.outputTokens)} tok</div>
          <div className="text-ink-muted">{formatUsd(session.totals.estimatedCostUsd)}</div>
        </div>
      </button>
      {open && (
        <div className="border-t border-surface-border px-3 py-3">
          <StepsTable steps={session.steps} emptyLabel="No LLM calls recorded." />
        </div>
      )}
    </div>
  );
}

export function AgentUsagePage({ open, onClose, settings }: Props) {
  const [data, setData] = useState<AgentUsageResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [liveTick, setLiveTick] = useState(0);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setData(await fetchAgentUsage());
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load usage");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    void refresh();
  }, [open, refresh]);

  useEffect(() => {
    if (!open) return;
    const cleanup = subscribeLiveAgentUsage(() => setLiveTick((n) => n + 1));
    return () => {
      void cleanup;
    };
  }, [open]);

  const live = useMemo(() => getLiveAgentUsage(), [liveTick]);
  const agentStreaming = isAgentStreaming();

  const currentSession = useMemo(() => {
    if (agentStreaming && live.steps.length > 0) {
      return {
        id: "live",
        startedAt: live.steps[0]?.at ?? new Date().toISOString(),
        provider: settings?.provider ?? live.steps[0]?.provider ?? "—",
        model: settings?.model ?? live.steps[0]?.model ?? "—",
        steps: live.steps,
        totals: live.totals,
      } satisfies AgentLLMUsageSession;
    }
    return data?.current ?? null;
  }, [agentStreaming, live, data?.current, settings]);

  const handleClear = async () => {
    if (!confirm("Clear all saved LLM usage history?")) return;
    try {
      await clearAgentUsageHistory();
      await refresh();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to clear history");
    }
  };

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[60] flex flex-col bg-surface">
      <header className="flex h-12 shrink-0 items-center justify-between border-b border-surface-border px-4">
        <div className="flex items-center gap-3">
          <button className="btn-icon" onClick={onClose} aria-label="Back">
            <ArrowLeft size={16} />
          </button>
          <div className="flex items-center gap-2">
            <Coins size={16} className="text-accent-hover" />
            <div>
              <h1 className="text-sm font-semibold text-ink">LLM Usage Debug</h1>
              <p className="text-[10px] text-ink-muted">
                Tokens, cache, latency, and estimated cost per agent call
              </p>
            </div>
          </div>
        </div>
        <div className="flex items-center gap-2">
          {agentStreaming && (
            <span className="rounded-full bg-accent/15 px-2 py-0.5 text-[10px] text-accent-hover">
              Agent running
            </span>
          )}
          <button
            className="btn-ghost py-1.5 px-2.5 text-xs gap-1.5"
            onClick={() => void refresh()}
            disabled={loading}
          >
            <RefreshCw size={12} className={loading ? "animate-spin" : ""} />
            Refresh
          </button>
          <button
            className="btn-ghost py-1.5 px-2.5 text-xs gap-1.5 text-danger-text"
            onClick={() => void handleClear()}
          >
            <Trash2 size={12} />
            Clear history
          </button>
        </div>
      </header>

      <div className="flex-1 overflow-y-auto p-4 space-y-5">
        {settings && (
          <div className="rounded-lg border border-surface-border bg-surface-raised px-3 py-2 text-[11px] text-ink-muted">
            Active config: <span className="text-ink-secondary">{settings.provider}</span> ·{" "}
            <span className="font-mono text-ink-secondary">{settings.model}</span>
          </div>
        )}

        {error && (
          <p className="rounded-lg border border-danger/30 bg-danger-muted px-3 py-2 text-[12px] text-danger-text">
            {error}
          </p>
        )}

        {data && <TotalsGrid totals={data.allTime} title="All-time (saved sessions)" />}

        <div>
          <h3 className="mb-2 text-[12px] font-medium text-ink-secondary">
            {agentStreaming ? "Current session (live)" : "Latest session"}
          </h3>
          {currentSession ? (
            <div className="space-y-3">
              <TotalsGrid totals={currentSession.totals} />
              <StepsTable steps={currentSession.steps} emptyLabel="Waiting for first LLM response…" />
            </div>
          ) : (
            <p className="text-[12px] text-ink-muted">
              No agent session yet. Send a message to the agent to see usage.
            </p>
          )}
        </div>

        {data && data.history.length > 0 && (
          <div>
            <h3 className="mb-2 text-[12px] font-medium text-ink-secondary">
              Past sessions ({data.history.length})
            </h3>
            <div className="space-y-2">
              {data.history.map((session, i) => (
                <SessionBlock key={session.id} session={session} defaultOpen={i === 0} />
              ))}
            </div>
          </div>
        )}

        <p className="text-[10px] text-ink-muted">
          Cost estimates use published OpenRouter/Anthropic list prices where known. OpenRouter may report
          exact cost on paid models. History is stored in ~/.choreo/agent-usage-log.json.
        </p>
      </div>
    </div>
  );
}
