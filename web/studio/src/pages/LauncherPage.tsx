import { useCallback, useEffect, useMemo, useState } from "react";
import {
  CheckCircle2,
  AlertCircle,
  AlertTriangle,
  Info,
  RefreshCw,
  Smartphone,
  Loader2,
  ArrowRight,
} from "lucide-react";
import { canLaunch, fetchDiagnostics } from "@/features/launcher/api";
import type { DiagnosticCheck, DiagnosticsResponse } from "@/shared/types";

// Launcher is the preflight screen rendered at /launcher when choreo studio
// boots in --gui mode. It runs environment diagnostics, lets the user pick a
// device/AVD/simulator, and gates the "Launch Studio" button until required
// checks pass.
export default function LauncherPage() {
  const [data, setData] = useState<DiagnosticsResponse | null>(null);
  const [error, setError] = useState<string>("");
  const [refreshing, setRefreshing] = useState(false);

  const refresh = useCallback(async () => {
    setRefreshing(true);
    setError("");
    try {
      const d = await fetchDiagnostics();
      setData(d);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const ready = useMemo(() => (data ? canLaunch(data.checks) : false), [data]);

  return (
    <div className="min-h-screen bg-[#1e1e1e] text-ink">
      <div className="mx-auto max-w-3xl px-6 py-10">
        <header className="mb-8 flex items-start justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight">Choreo Studio</h1>
            <p className="mt-1 text-sm text-ink-secondary">
              Verifying your environment before launching Studio.
            </p>
          </div>
          <button
            type="button"
            className="btn-ghost"
            onClick={() => void refresh()}
            disabled={refreshing}
            aria-label="Re-run diagnostics"
          >
            {refreshing ? <Loader2 size={14} className="animate-spin" /> : <RefreshCw size={14} />}
            Refresh
          </button>
        </header>

        {error && (
          <div className="mb-6 rounded-md border border-danger/30 bg-danger-muted px-4 py-3 text-sm text-danger-text">
            {error}
          </div>
        )}

        {!data && !error && (
          <div className="flex items-center gap-3 text-ink-muted">
            <Loader2 size={16} className="animate-spin" />
            Running checks…
          </div>
        )}

        {data && (
          <>
            <Section title="Environment">
              <ul className="space-y-2">
                {data.checks.map((c) => (
                  <CheckRow key={c.id} check={c} />
                ))}
              </ul>
            </Section>

            <Section title="Devices and emulators">
              <DeviceList data={data} />
            </Section>

            <div className="mt-10 flex items-center justify-between gap-4 border-t border-surface-border pt-6">
              <p className="text-xs text-ink-muted">
                {ready
                  ? "Ready to launch."
                  : "Some required checks failed. Resolve them, then click Refresh."}
              </p>
              <button
                type="button"
                className="btn-primary"
                disabled={!ready}
                onClick={() => {
                  // Same window, same server, same socket connections — the
                  // SPA fallback in pkg/studio/assets.go serves index.html and
                  // App.tsx mounts.
                  window.location.assign("/");
                }}
              >
                Launch Studio
                <ArrowRight size={14} />
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mb-6">
      <h2 className="section-label mb-2">{title}</h2>
      <div className="panel p-4">{children}</div>
    </section>
  );
}

function CheckRow({ check }: { check: DiagnosticCheck }) {
  const Icon = iconFor(check.status);
  const tone = toneFor(check.status);
  return (
    <li className="flex items-start gap-3">
      <Icon size={16} className={`mt-0.5 shrink-0 ${tone}`} />
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline gap-2">
          <span className="text-sm font-medium text-ink">{check.label}</span>
          {check.required && (
            <span className="text-2xs uppercase tracking-wider text-ink-muted">required</span>
          )}
        </div>
        {check.detail && <p className="mt-0.5 text-xs text-ink-secondary break-all">{check.detail}</p>}
        {check.hint && check.status !== "ok" && <p className="mt-0.5 text-xs text-ink-muted">{check.hint}</p>}
      </div>
    </li>
  );
}

function DeviceList({ data }: { data: DiagnosticsResponse }) {
  const hasAny = data.devices.length > 0 || data.avds.length > 0 || data.simulators.length > 0;
  if (!hasAny) {
    return (
      <p className="text-sm text-ink-muted">
        No connected devices, AVDs, or simulators found yet. Plug in a device or start an emulator, then click
        Refresh.
      </p>
    );
  }
  return (
    <div className="space-y-4">
      {data.devices.length > 0 && (
        <DeviceGroup title="Connected">
          {data.devices.map((d) => (
            <DeviceChip key={`dev-${d.id}`} name={d.name} meta={`${d.platform} · ${d.type}`} live />
          ))}
        </DeviceGroup>
      )}
      {data.avds.length > 0 && (
        <DeviceGroup title="Android emulators (AVDs)">
          {data.avds.map((a) => (
            <DeviceChip key={`avd-${a.name}`} name={a.name} meta="Android emulator" live={a.running} />
          ))}
        </DeviceGroup>
      )}
      {data.simulators.length > 0 && (
        <DeviceGroup title="iOS simulators">
          {data.simulators.slice(0, 12).map((s) => (
            <DeviceChip key={`sim-${s.udid}`} name={s.name} meta={s.state} live={s.state === "Booted"} />
          ))}
        </DeviceGroup>
      )}
    </div>
  );
}

function DeviceGroup({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div>
      <p className="section-label mb-2">{title}</p>
      <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2">{children}</ul>
    </div>
  );
}

function DeviceChip({ name, meta, live }: { name: string; meta: string; live?: boolean }) {
  return (
    <li className="flex items-center gap-2 rounded-md border border-surface-border bg-surface-raised px-3 py-2">
      <Smartphone size={14} className="shrink-0 text-ink-muted" />
      <div className="min-w-0 flex-1">
        <p className="truncate text-xs text-ink">{name}</p>
        <p className="truncate text-2xs text-ink-muted">{meta}</p>
      </div>
      <span className={`status-dot ${live ? "status-dot-live" : ""}`} aria-hidden />
    </li>
  );
}

function iconFor(status: DiagnosticCheck["status"]) {
  switch (status) {
    case "ok":
      return CheckCircle2;
    case "error":
      return AlertCircle;
    case "warn":
      return AlertTriangle;
    default:
      return Info;
  }
}

function toneFor(status: DiagnosticCheck["status"]) {
  switch (status) {
    case "ok":
      return "text-success-text";
    case "error":
      return "text-danger-text";
    case "warn":
      return "text-warning-text";
    default:
      return "text-ink-muted";
  }
}
