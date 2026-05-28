import { useCallback, useEffect, useState } from "react";
import { Monitor, Play, RefreshCw, Smartphone, X } from "lucide-react";
import { attachDevice, fetchDevices, launchEmulator } from "@/features/device/api";
import { fetchDiagnostics } from "@/features/launcher/api";
import type { DeviceSummary, DiagnosticAVD, PlatformInfo } from "@/shared/types";

interface Props {
  attached: boolean;
  platformInfo: PlatformInfo | null;
  onAttach: (info: PlatformInfo) => void;
  onDetach: () => void;
}

export function DeviceCard({ attached, platformInfo, onAttach, onDetach }: Props) {
  const [devices, setDevices] = useState<DeviceSummary[]>([]);
  const [selected, setSelected] = useState<string>("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const [avds, setAvds] = useState<DiagnosticAVD[]>([]);
  const [launchBusy, setLaunchBusy] = useState(false);
  const [launchError, setLaunchError] = useState("");

  const refresh = useCallback(
    async (silent = false) => {
      if (!silent) setRefreshing(true);
      try {
        const [list, diag] = await Promise.all([fetchDevices(), fetchDiagnostics()]);
        setDevices(list);
        setAvds(diag.avds ?? []);
        if (!selected && list.length > 0) setSelected(list[0].id);
      } catch {
        /* ignore */
      } finally {
        setRefreshing(false);
      }
    },
    [selected],
  );

  useEffect(() => {
    refresh();
    const id = window.setInterval(() => refresh(true), 5000);
    return () => window.clearInterval(id);
  }, [refresh]);

  const selectedDevice = devices.find((d) => d.id === selected);

  const attach = async () => {
    if (!selectedDevice) return;
    setLoading(true);
    setError("");
    try {
      const driver = selectedDevice.platform === "ios" ? "wda" : "uiautomator2";
      const resp = await attachDevice(selectedDevice.id, selectedDevice.platform, driver);
      onAttach(resp.platformInfo);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Attach failed");
    } finally {
      setLoading(false);
    }
  };

  const launchAvd = async (name: string) => {
    if (launchBusy) return;
    setLaunchBusy(true);
    setLaunchError("");
    setError("");
    try {
      const { serial } = await launchEmulator(name);
      // Poll until ADB picks up the booted emulator (up to ~30s)
      for (let i = 0; i < 20; i++) {
        await new Promise((r) => setTimeout(r, 1500));
        const list = await fetchDevices();
        setDevices(list);
        const booted = list.find((d) => d.id === serial);
        if (booted) {
          setSelected(serial);
          setLoading(true);
          try {
            const driver = booted.platform === "ios" ? "wda" : "uiautomator2";
            const resp = await attachDevice(booted.id, booted.platform, driver);
            onAttach(resp.platformInfo);
          } catch {
            // Auto-attach is best-effort; user can still click Connect
          } finally {
            setLoading(false);
          }
          return;
        }
      }
      setLaunchError("Emulator booted but not detected — run: adb devices");
    } catch (e) {
      setLaunchError(e instanceof Error ? e.message : "Launch failed");
    } finally {
      setLaunchBusy(false);
    }
  };

  if (attached && platformInfo) {
    const appLabel = platformInfo.appId ? platformInfo.appId.split(".").slice(-2).join(".") : null;
    return (
      <div className="flex items-center gap-2.5 rounded-lg bg-success-muted px-3 py-2 ring-1 ring-success/25">
        <span className="status-dot status-dot-live h-2 w-2 shrink-0" />
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium text-ink">{platformInfo.deviceName}</div>
          <div className="truncate text-2xs text-success-text/80">
            {platformInfo.platform.toUpperCase()} {platformInfo.osVersion}
          </div>
          {appLabel && (
            <div className="truncate text-2xs text-ink-muted font-mono mt-0.5" title={platformInfo.appId}>
              {appLabel}
              {platformInfo.appVersion ? ` · v${platformInfo.appVersion}` : ""}
            </div>
          )}
        </div>
        <button
          className="btn-icon text-ink-muted hover:text-danger-text shrink-0"
          data-tooltip="Detach"
          onClick={onDetach}
        >
          <X size={13} />
        </button>
      </div>
    );
  }

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <span className="section-label">Device</span>
        <button className="btn-icon" data-tooltip="Refresh" onClick={() => refresh()}>
          <RefreshCw size={13} className={refreshing ? "animate-spin" : ""} />
        </button>
      </div>

      {error && <p className="text-2xs text-danger-text">{error}</p>}

      {devices.length === 0 && avds.length === 0 ? (
        <p className="py-2 text-xs text-ink-muted">
          No devices, simulators, or emulators detected. Plug in a device or start an emulator.
        </p>
      ) : (
        <div className="space-y-1">
          {devices.map((d) => (
            <button
              key={d.id}
              onClick={() => setSelected(d.id)}
              className={`flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-sm transition-colors duration-100 ${
                selected === d.id
                  ? "bg-accent-muted ring-1 ring-accent/25 text-ink"
                  : "text-ink-secondary hover:bg-surface-hover"
              }`}
            >
              {d.platform === "ios" ? (
                <Smartphone size={14} className="shrink-0 text-ink-muted" />
              ) : (
                <Monitor size={14} className="shrink-0 text-ink-muted" />
              )}
              <span className="min-w-0 flex-1 truncate">{d.name}</span>
              <span className="badge-neutral text-2xs uppercase">{d.platform}</span>
            </button>
          ))}

          {/* Stopped Android emulators — show as launchable rows */}
          {avds
            .filter((a) => !a.running)
            .filter((a) => !devices.some((d) => d.name === a.name))
            .map((a) => (
              <button
                key={a.name}
                onClick={() => void launchAvd(a.name)}
                disabled={launchBusy}
                className="flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-sm text-ink-secondary hover:bg-surface-hover transition-colors disabled:opacity-50"
              >
                <Play size={12} className="shrink-0 text-accent-hover" />
                <span className="min-w-0 flex-1 truncate">{a.name}</span>
                <span className="text-2xs text-ink-muted">emulator</span>
              </button>
            ))}
        </div>
      )}

      {(error || launchError) && <p className="text-2xs text-danger-text">{error || launchError}</p>}

      <button className="btn-primary w-full mt-1" disabled={!selected || loading} onClick={attach}>
        {loading ? "Connecting…" : launchBusy ? "Booting…" : "Connect"}
      </button>
    </div>
  );
}
