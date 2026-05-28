import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowDownLeft, ArrowUpRight, Globe, Search, ShieldCheck, Trash2 } from "lucide-react";
import {
  clearNetworkLog,
  disableMacNetworkProxy,
  enableMacNetworkProxy,
  setupIOSNetworkCapture,
} from "@/features/network/api";
import type { NetworkEntry, NetworkProxyInfo, SecurityFinding } from "@/shared/types";

import { highestSeverity, severityClass } from "@/shared/hooks/useSecurityStream";

interface Props {
  entries: NetworkEntry[];
  connected: boolean;
  supported: boolean;
  proxy?: NetworkProxyInfo | null;
  platform?: string;
  isSimulator?: boolean;
  findingsByRequest?: Record<string, SecurityFinding[]>;
  totalFindings?: number;
  onClear: () => void;
  onRefreshProxy?: () => Promise<unknown>;
}

type DetailTab = "overview" | "security" | "req-headers" | "req-body" | "res-headers" | "res-body";

const NOISE_PATTERNS = [
  /cursor\.sh/i,
  /apple-cloudkit/i,
  /gvt2\.com/i,
  /google-analytics/i,
  /smoot\.apple/i,
  /beacons?\./i,
];

function isSystemNoise(url: string) {
  return NOISE_PATTERNS.some((re) => re.test(url));
}

function countsFromFindings(findings?: SecurityFinding[]) {
  if (!findings?.length) return undefined;
  const counts: Record<string, number> = {};
  for (const f of findings) counts[f.severity] = (counts[f.severity] ?? 0) + 1;
  return counts;
}

function methodColor(method: string) {
  switch (method.toUpperCase()) {
    case "GET":
      return "text-accent-hover bg-accent-muted";
    case "POST":
      return "text-success bg-success-muted";
    case "PUT":
    case "PATCH":
      return "text-warning bg-warning-muted";
    case "DELETE":
      return "text-danger-text bg-danger-muted";
    case "CONNECT":
      return "text-ink-secondary bg-surface-hover";
    default:
      return "text-ink-muted bg-surface-hover";
  }
}

function statusColor(status: number | undefined, failed?: boolean) {
  const s = status ?? 0;
  if (failed) return "text-danger-text";
  if (s === 0) return "text-ink-muted";
  if (s >= 200 && s < 300) return "text-success-text";
  if (s >= 300 && s < 400) return "text-accent-hover";
  if (s >= 400) return "text-danger-text";
  return "text-ink-muted";
}

function formatDuration(ms?: number) {
  if (!ms) return "—";
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}

function formatTime(ts: number) {
  return new Date(ts).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

function shortURL(url: string) {
  try {
    const u = new URL(url);
    const path = u.pathname + u.search;
    return path.length > 60 ? path.slice(0, 57) + "…" : path || u.host;
  } catch {
    return url.length > 60 ? url.slice(0, 57) + "…" : url;
  }
}

function HeadersBlock({ headers }: { headers?: Record<string, string> }) {
  if (!headers || Object.keys(headers).length === 0) {
    return <p className="text-[12px] text-ink-muted italic">No headers</p>;
  }
  return (
    <div className="space-y-1">
      {Object.entries(headers).map(([k, v]) => (
        <div key={k} className="flex gap-2 text-[12px] font-mono leading-5">
          <span className="shrink-0 text-ink-muted">{k}:</span>
          <span className="min-w-0 break-all text-ink-secondary">{v}</span>
        </div>
      ))}
    </div>
  );
}

function BodyBlock({ body, label }: { body?: string; label: string }) {
  if (!body) {
    return <p className="text-[12px] text-ink-muted italic">No {label.toLowerCase()}</p>;
  }
  let formatted = body;
  try {
    formatted = JSON.stringify(JSON.parse(body), null, 2);
  } catch {
    // keep raw
  }
  return (
    <pre className="overflow-auto rounded-lg bg-surface-raised p-3 text-[11px] font-mono leading-5 text-ink-secondary ring-1 ring-surface-border">
      {formatted}
    </pre>
  );
}

export function NetworkPanel({
  entries,
  connected,
  supported,
  proxy,
  platform,
  isSimulator,
  findingsByRequest = {},
  totalFindings = 0,
  onClear,
  onRefreshProxy,
}: Props) {
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const [detailTab, setDetailTab] = useState<DetailTab>("overview");
  const [installMsg, setInstallMsg] = useState("");
  const [macProxyEnabled, setMacProxyEnabled] = useState(false);
  const [macProxyBusy, setMacProxyBusy] = useState(false);
  const [setupBusy, setSetupBusy] = useState(false);
  const [hideNoise, setHideNoise] = useState(true);
  const listRef = useRef<HTMLDivElement>(null);
  const [autoScroll, setAutoScroll] = useState(true);

  const isIOS = platform === "ios";
  const proxyHost = isSimulator ? proxy?.localHost : proxy?.host;
  const proxyPort = proxy?.localPort ?? proxy?.port;

  useEffect(() => {
    setMacProxyEnabled(!!proxy?.macProxy?.enabled);
  }, [proxy?.macProxy?.enabled]);

  const visible = useMemo(() => {
    let list = entries.filter((e) => e.method.toUpperCase() !== "CONNECT");
    if (hideNoise) list = list.filter((e) => !isSystemNoise(e.url));
    return list;
  }, [entries, hideNoise]);

  const capturing = macProxyEnabled || !!proxy?.macProxy?.enabled;
  const certReady = !!proxy?.cert?.macTrusted && !!proxy?.cert?.simulatorInstalled;
  const showDecryptWarning = capturing && supported && !certReady;

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return visible;
    return visible.filter(
      (e) =>
        e.url.toLowerCase().includes(q) ||
        e.method.toLowerCase().includes(q) ||
        String(e.status).includes(q) ||
        e.resourceType?.toLowerCase().includes(q),
    );
  }, [visible, filter]);

  const selected = useMemo(
    () => filtered.find((e) => e.id === selectedId) ?? filtered[filtered.length - 1] ?? null,
    [filtered, selectedId],
  );

  useEffect(() => {
    if (!listRef.current) return;
    const el = listRef.current;
    // Re-enable auto-scroll if user is at the bottom when new entries arrive
    const atBottom = el.scrollTop + el.clientHeight >= el.scrollHeight - 24;
    if (atBottom) setAutoScroll(true);
    if (autoScroll && atBottom) {
      el.scrollTop = el.scrollHeight;
    }
  }, [entries, autoScroll]);

  useEffect(() => {
    if (selected && !selectedId) {
      setSelectedId(selected.id);
    }
  }, [selected, selectedId]);

  const handleClear = async () => {
    try {
      await clearNetworkLog();
      onClear();
      setSelectedId(null);
    } catch {
      // ignore
    }
  };

  const handleSetupIOS = async () => {
    setSetupBusy(true);
    setInstallMsg("");
    try {
      const res = await setupIOSNetworkCapture();
      setMacProxyEnabled(!!res.macProxy?.enabled);
      let msg = res.message ?? "Network capture is active";
      if (res.certError) {
        msg = `${msg} Simulator cert: ${res.certError}`;
      }
      if (res.macCertError) {
        msg = `${msg} Mac cert trust failed — re-run setup or download the CA. (${res.macCertError})`;
      }
      setInstallMsg(msg);
      await onRefreshProxy?.();
    } catch (e) {
      setInstallMsg(e instanceof Error ? e.message : "Setup failed");
    } finally {
      setSetupBusy(false);
    }
  };

  const handleMacProxy = async () => {
    setMacProxyBusy(true);
    setInstallMsg("");
    try {
      if (macProxyEnabled) {
        const res = await disableMacNetworkProxy();
        if (res.error) throw new Error(res.error);
        setMacProxyEnabled(!!res.macProxy?.enabled);
        setInstallMsg("Network capture stopped — Mac proxy settings restored.");
        await onRefreshProxy?.();
      } else if (isIOS && isSimulator) {
        await handleSetupIOS();
      } else {
        const res = await enableMacNetworkProxy();
        setMacProxyEnabled(!!res.macProxy?.enabled);
        setInstallMsg(
          res.macProxy?.service
            ? `Mac proxy enabled on "${res.macProxy.service}" — device traffic will route through Studio.`
            : "Mac proxy enabled.",
        );
        await onRefreshProxy?.();
      }
    } catch (e) {
      setInstallMsg(e instanceof Error ? e.message : "Failed to configure Mac proxy");
    } finally {
      setMacProxyBusy(false);
    }
  };

  const detailTabs: { id: DetailTab; label: string; show: boolean }[] = [
    { id: "overview", label: "Overview", show: true },
    {
      id: "security",
      label: "Security",
      show: !!(selected && (findingsByRequest[selected.id]?.length ?? 0) > 0),
    },
    { id: "req-headers", label: "Request Headers", show: !!selected?.requestHeaders },
    { id: "req-body", label: "Request Body", show: !!selected?.requestBody },
    { id: "res-headers", label: "Response Headers", show: !!selected?.responseHeaders },
    { id: "res-body", label: "Response Body", show: !!selected?.responseBody },
  ];

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-surface-border px-3">
        <Globe size={14} className="text-ink-muted" />
        <span className="section-label">Requests</span>
        {capturing && <span className="badge-pass text-[10px]">Capturing</span>}
        <span
          className={`status-dot ${connected && supported ? "status-dot-live" : ""}`}
          title={connected ? "Live capture active" : "Connecting to capture stream…"}
        />
        <div className="relative ml-2 flex-1 max-w-xs">
          <Search size={12} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-ink-muted" />
          <input
            className="input py-1 pl-7 text-[12px]"
            placeholder="Filter URL, method, status…"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
        <span className="text-[11px] text-ink-muted">{filtered.length} requests</span>
        {totalFindings > 0 && (
          <span
            className="rounded-full bg-danger-muted px-2 py-0.5 text-[10px] font-medium text-danger-text"
            title="Local rule scan — no AI tokens used"
          >
            {totalFindings} rule finding{totalFindings === 1 ? "" : "s"}
          </span>
        )}
        <label className="flex items-center gap-1 text-[10px] text-ink-muted cursor-pointer select-none">
          <input
            type="checkbox"
            checked={hideNoise}
            onChange={(e) => setHideNoise(e.target.checked)}
            className="rounded"
          />
          Hide Mac noise
        </label>
        <button className="btn-icon" data-tooltip="Clear" onClick={handleClear}>
          <Trash2 size={13} />
        </button>
      </div>

      {showDecryptWarning && (
        <div className="shrink-0 border-b border-warning/30 bg-warning-muted px-4 py-3">
          <div className="flex items-start gap-3">
            <ShieldCheck size={16} className="mt-0.5 shrink-0 text-warning-text" />
            <div className="min-w-0 flex-1">
              <p className="text-[13px] font-medium text-ink-secondary">HTTPS not decrypted yet</p>
              <p className="mt-1 text-[12px] text-ink-muted">
                Trust the Studio CA on your Mac and simulator to inspect request headers and bodies.
                {proxy?.certUrl ? (
                  <>
                    {" "}
                    <a className="text-accent-hover underline" href={proxy.certUrl} download>
                      Download CA certificate
                    </a>
                  </>
                ) : null}
              </p>
            </div>
            {isIOS && isSimulator && (
              <button
                className="btn-primary shrink-0 py-1 px-3 text-[11px]"
                disabled={setupBusy || macProxyBusy}
                onClick={() => void handleSetupIOS()}
              >
                Trust CA
              </button>
            )}
          </div>
        </div>
      )}

      {proxy?.running && !capturing && isIOS && isSimulator && (
        <div className="shrink-0 border-b border-surface-border bg-surface-raised/40 px-4 py-3">
          <div className="flex items-center gap-3">
            <ShieldCheck size={16} className="shrink-0 text-ink-muted" />
            <div className="min-w-0 flex-1">
              <p className="text-[13px] font-medium text-ink-secondary">Network capture is off</p>
              <p className="mt-1 text-[12px] text-ink-muted">
                {setupBusy || macProxyBusy
                  ? "Installing cert and enabling proxy…"
                  : installMsg || "Start capture to route simulator traffic through Studio."}
              </p>
            </div>
            <button
              className="btn-primary py-1 px-3 text-[11px]"
              disabled={setupBusy || macProxyBusy}
              onClick={() => void handleSetupIOS()}
            >
              Start capture
            </button>
          </div>
        </div>
      )}

      {proxy?.running && capturing && (
        <div className="shrink-0 border-b border-surface-border px-4 py-2 text-[11px] text-ink-muted">
          Capturing simulator traffic. Use your app — requests appear below.{" "}
          <button
            className="text-ink-secondary underline hover:text-ink disabled:opacity-50"
            disabled={macProxyBusy}
            onClick={() => void handleMacProxy()}
          >
            Stop capture
          </button>
        </div>
      )}

      {proxy?.running && !capturing && !isIOS && (
        <div className="shrink-0 border-b border-surface-border bg-surface-raised/40 px-4 py-3 text-[12px] text-ink-muted">
          Set device proxy to{" "}
          <span className="text-ink-secondary">
            {proxyHost}:{proxyPort}
          </span>
        </div>
      )}

      {!supported ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
          <Globe size={28} className="text-ink-faint" />
          <p className="text-[13px] text-ink-muted">Network capture starting…</p>
          <p className="max-w-sm text-[12px] text-ink-muted">
            Restart Studio if this message persists. The proxy should start automatically on port 9082.
          </p>
        </div>
      ) : filtered.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
          <ArrowUpRight size={28} className="text-ink-faint" />
          <p className="text-[13px] text-ink-muted">
            {capturing ? "Waiting for requests…" : "No requests yet"}
          </p>
          <p className="max-w-sm text-[12px] text-ink-muted">
            {capturing
              ? "Open or reload your app in the simulator to generate API calls."
              : isIOS && isSimulator
                ? "Click Start capture above to begin recording requests."
                : "Configure the device proxy, then start capture."}
          </p>
        </div>
      ) : (
        <div className="flex flex-1 min-h-0">
          <div
            ref={listRef}
            onScroll={() => {
              const el = listRef.current;
              if (!el) return;
              const atBottom = el.scrollTop + el.clientHeight >= el.scrollHeight - 24;
              setAutoScroll(atBottom);
            }}
            className="w-[42%] shrink-0 overflow-y-auto border-r border-surface-border"
          >
            {filtered.map((entry) => {
              const active = selected?.id === entry.id;
              const sev = highestSeverity(
                entry.findingCounts ?? countsFromFindings(findingsByRequest[entry.id]),
              );
              return (
                <button
                  key={entry.id}
                  onClick={() => {
                    setSelectedId(entry.id);
                    setDetailTab("overview");
                  }}
                  className={`flex w-full items-start gap-2 border-b border-surface-border/50 px-3 py-2 text-left transition-colors ${
                    active ? "bg-accent/10" : "hover:bg-surface-hover"
                  }`}
                >
                  <span
                    className={`mt-0.5 shrink-0 rounded px-1.5 py-0.5 text-[10px] font-bold uppercase ${methodColor(entry.method)}`}
                  >
                    {entry.method}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[12px] text-ink-secondary" title={entry.url}>
                      {shortURL(entry.url)}
                    </div>
                    <div className="mt-0.5 flex items-center gap-2 text-[10px] text-ink-muted">
                      <span>{formatTime(entry.startedAt)}</span>
                      {entry.resourceType && <span>{entry.resourceType}</span>}
                    </div>
                  </div>
                  <div className="shrink-0 text-right">
                    {sev && (
                      <span
                        className={`mb-1 inline-block rounded px-1.5 py-0.5 text-[9px] font-semibold uppercase ${severityClass(sev)}`}
                      >
                        {sev}
                      </span>
                    )}
                    <div
                      className={`text-[12px] font-mono font-medium ${statusColor(entry.status, entry.failed)}`}
                    >
                      {entry.failed ? "FAIL" : entry.status || "…"}
                    </div>
                    <div className="text-[10px] text-ink-muted">{formatDuration(entry.durationMs)}</div>
                  </div>
                </button>
              );
            })}
          </div>

          <div className="flex min-w-0 flex-1 flex-col">
            {selected ? (
              <>
                <div className="shrink-0 border-b border-surface-border px-4 py-3">
                  <div className="flex items-start gap-2">
                    <span
                      className={`shrink-0 rounded px-2 py-0.5 text-[11px] font-bold uppercase ${methodColor(selected.method)}`}
                    >
                      {selected.method}
                    </span>
                    <span
                      className={`shrink-0 font-mono text-[13px] font-semibold ${statusColor(selected.status, selected.failed)}`}
                    >
                      {selected.failed
                        ? "Failed"
                        : selected.status || (selected.method === "CONNECT" ? "Tunnel" : "Pending")}
                      {selected.statusText && selected.method === "CONNECT"
                        ? " — HTTPS not decrypted"
                        : selected.statusText
                          ? ` ${selected.statusText}`
                          : ""}
                    </span>
                    <span className="ml-auto text-[11px] text-ink-muted">
                      {formatDuration(selected.durationMs)}
                    </span>
                  </div>
                  <p className="mt-2 break-all font-mono text-[12px] text-ink-muted">{selected.url}</p>
                  {selected.failed && selected.errorText && (
                    <p className="mt-2 text-[12px] text-danger-text">{selected.errorText}</p>
                  )}
                </div>

                <div className="flex shrink-0 gap-1 border-b border-surface-border px-3 py-1.5 overflow-x-auto">
                  {detailTabs
                    .filter((t) => t.show || t.id === "overview")
                    .map((tab) => (
                      <button
                        key={tab.id}
                        onClick={() => setDetailTab(tab.id)}
                        className={`shrink-0 rounded-md px-2.5 py-1 text-[11px] font-medium transition-colors ${
                          detailTab === tab.id
                            ? "bg-surface-hover text-ink"
                            : "text-ink-muted hover:text-ink-secondary"
                        }`}
                      >
                        {tab.label}
                      </button>
                    ))}
                </div>

                <div className="flex-1 min-h-0 overflow-y-auto p-4">
                  {detailTab === "overview" && (
                    <div className="space-y-4">
                      <div className="grid grid-cols-2 gap-3">
                        <div className="panel p-3">
                          <div className="mb-2 flex items-center gap-1.5 text-[10px] uppercase tracking-wider text-ink-muted">
                            <ArrowUpRight size={11} /> Request
                          </div>
                          <HeadersBlock headers={selected.requestHeaders} />
                        </div>
                        <div className="panel p-3">
                          <div className="mb-2 flex items-center gap-1.5 text-[10px] uppercase tracking-wider text-ink-muted">
                            <ArrowDownLeft size={11} /> Response
                          </div>
                          <HeadersBlock headers={selected.responseHeaders} />
                        </div>
                      </div>
                      {selected.requestBody && (
                        <div>
                          <p className="mb-2 text-[10px] uppercase tracking-wider text-ink-muted">
                            Request body
                          </p>
                          <BodyBlock body={selected.requestBody} label="body" />
                        </div>
                      )}
                      {selected.responseBody && (
                        <div>
                          <p className="mb-2 text-[10px] uppercase tracking-wider text-ink-muted">
                            Response body
                          </p>
                          <BodyBlock body={selected.responseBody} label="body" />
                        </div>
                      )}
                    </div>
                  )}
                  {detailTab === "security" && selected && (
                    <div className="space-y-3">
                      {(findingsByRequest[selected.id] ?? []).map((f) => (
                        <div key={f.id} className="panel p-3">
                          <div className="mb-2 flex items-center gap-2">
                            <span
                              className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${severityClass(f.severity)}`}
                            >
                              {f.severity}
                            </span>
                            <span className="text-[10px] uppercase tracking-wider text-ink-muted">
                              {f.category}
                            </span>
                          </div>
                          <p className="text-[13px] font-medium text-ink-secondary">{f.title}</p>
                          <p className="mt-1 text-[12px] text-ink-muted">{f.detail}</p>
                          {f.evidence && (
                            <pre className="mt-2 overflow-auto rounded bg-surface-raised p-2 text-[11px] font-mono text-ink-muted ring-1 ring-surface-border">
                              {f.evidence}
                            </pre>
                          )}
                          {f.remediation && (
                            <p className="mt-2 text-[12px] text-accent-hover">{f.remediation}</p>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                  {detailTab === "req-headers" && <HeadersBlock headers={selected.requestHeaders} />}
                  {detailTab === "req-body" && <BodyBlock body={selected.requestBody} label="request body" />}
                  {detailTab === "res-headers" && <HeadersBlock headers={selected.responseHeaders} />}
                  {detailTab === "res-body" && (
                    <BodyBlock body={selected.responseBody} label="response body" />
                  )}
                </div>
              </>
            ) : (
              <div className="flex flex-1 items-center justify-center text-[12px] text-ink-muted">
                Select a request to inspect
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
