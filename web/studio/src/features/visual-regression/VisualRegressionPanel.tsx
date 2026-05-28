import { useCallback, useEffect, useState } from "react";
import { Eye, Plus, RefreshCw, ShieldCheck, Trash2, X } from "lucide-react";
import {
  deleteBaseline,
  fetchBaselines,
  fetchVisualRegressionConfig,
  saveVisualRegressionConfig,
} from "@/features/visual-regression/api";

interface Region {
  x: number;
  y: number;
  width: number;
  height: number;
  label: string;
}

interface VRConfig {
  enabled: boolean;
  threshold: number;
  fail_on_diff: boolean;
  auto_baseline: boolean;
  ignore_regions: Region[];
}

const DEFAULT_CONFIG: VRConfig = {
  enabled: false,
  threshold: 0.1,
  fail_on_diff: false,
  auto_baseline: true,
  ignore_regions: [],
};

const PREDEFINED_REGIONS: Region[] = [
  { label: "Status Bar", x: 0, y: 0, width: 1080, height: 80 },
  { label: "Nav Bar", x: 0, y: 2320, width: 1080, height: 80 },
];

function Toggle({
  checked,
  onChange,
  label,
  description,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label: string;
  description?: string;
}) {
  return (
    <div className="flex items-start justify-between gap-3">
      <div className="flex-1 min-w-0">
        <span className="block text-[12px] text-ink-secondary leading-snug">{label}</span>
        {description && (
          <span className="block text-[11px] text-ink-muted mt-0.5 leading-snug">{description}</span>
        )}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        onClick={() => onChange(!checked)}
        className={`relative shrink-0 inline-flex h-5 w-9 items-center rounded-full transition-colors focus:outline-none ${
          checked ? "bg-accent" : "bg-surface-hover border border-surface-border"
        }`}
      >
        <span
          className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow transition-transform ${
            checked ? "translate-x-4.5" : "translate-x-0.5"
          }`}
        />
      </button>
    </div>
  );
}

export function VisualRegressionPanel() {
  const [config, setConfig] = useState<VRConfig>(DEFAULT_CONFIG);
  const [baselines, setBaselines] = useState<string[]>([]);
  const [loadingConfig, setLoadingConfig] = useState(true);
  const [loadingBaselines, setLoadingBaselines] = useState(true);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [saveSuccess, setSaveSuccess] = useState(false);

  const loadConfig = useCallback(() => {
    setLoadingConfig(true);
    fetchVisualRegressionConfig()
      .then(setConfig)
      .catch(() => setConfig(DEFAULT_CONFIG))
      .finally(() => setLoadingConfig(false));
  }, []);

  const loadBaselines = useCallback(() => {
    setLoadingBaselines(true);
    fetchBaselines()
      .then(setBaselines)
      .catch(() => setBaselines([]))
      .finally(() => setLoadingBaselines(false));
  }, []);

  useEffect(() => {
    loadConfig();
    loadBaselines();
  }, [loadConfig, loadBaselines]);

  const handleSave = async () => {
    setSaving(true);
    setSaveError("");
    setSaveSuccess(false);
    try {
      const saved = await saveVisualRegressionConfig(config);
      setConfig(saved);
      setSaveSuccess(true);
      setTimeout(() => setSaveSuccess(false), 2000);
    } catch (e) {
      setSaveError(e instanceof Error ? e.message : "Failed to save");
    } finally {
      setSaving(false);
    }
  };

  const handleDeleteBaseline = async (key: string) => {
    try {
      await deleteBaseline(key);
      setBaselines((prev) => prev.filter((k) => k !== key));
    } catch {
      // ignore
    }
  };

  const addRegion = () => {
    setConfig((c) => ({
      ...c,
      ignore_regions: [...c.ignore_regions, { label: "", x: 0, y: 0, width: 0, height: 0 }],
    }));
  };

  const removeRegion = (idx: number) => {
    setConfig((c) => ({
      ...c,
      ignore_regions: c.ignore_regions.filter((_, i) => i !== idx),
    }));
  };

  const updateRegion = (idx: number, patch: Partial<Region>) => {
    setConfig((c) => ({
      ...c,
      ignore_regions: c.ignore_regions.map((r, i) => (i === idx ? { ...r, ...patch } : r)),
    }));
  };

  const addPredefinedRegion = (r: Region) => {
    // Avoid duplicate labels
    if ((config.ignore_regions ?? []).some((existing) => existing.label === r.label)) return;
    setConfig((c) => ({ ...c, ignore_regions: [...c.ignore_regions, { ...r }] }));
  };

  if (loadingConfig) {
    return <div className="flex items-center justify-center h-32 text-[12px] text-ink-muted">Loading…</div>;
  }

  return (
    <div className="space-y-5 p-4">
      {/* Header */}
      <div className="flex items-center gap-2">
        <Eye size={14} className="text-ink-muted shrink-0" />
        <span className="text-[13px] font-semibold text-ink">Visual Regression</span>
        <div className="ml-auto">
          <Toggle
            checked={config.enabled}
            onChange={(v) => setConfig((c) => ({ ...c, enabled: v }))}
            label=""
          />
        </div>
      </div>

      {/* Settings section */}
      <div className="space-y-3">
        <span className="section-label flex items-center gap-1.5">
          <ShieldCheck size={11} />
          Settings
        </span>

        {/* Threshold slider */}
        <div>
          <div className="flex items-center justify-between mb-1.5">
            <label className="text-[12px] text-ink-secondary">Diff Threshold</label>
            <span className="text-[12px] font-mono text-accent">{config.threshold.toFixed(2)}%</span>
          </div>
          <input
            type="range"
            min={0}
            max={5}
            step={0.01}
            value={config.threshold}
            onChange={(e) => setConfig((c) => ({ ...c, threshold: parseFloat(e.target.value) }))}
            className="w-full h-1.5 rounded-full appearance-none bg-surface-hover accent-accent cursor-pointer"
          />
          <div className="flex justify-between text-[10px] text-ink-faint mt-1">
            <span>0%</span>
            <span>5%</span>
          </div>
        </div>

        <div className="divider" />

        <Toggle
          checked={config.fail_on_diff}
          onChange={(v) => setConfig((c) => ({ ...c, fail_on_diff: v }))}
          label="Fail on diff"
          description="Fail the test step when diff exceeds threshold (otherwise just warns)"
        />

        <Toggle
          checked={config.auto_baseline}
          onChange={(v) => setConfig((c) => ({ ...c, auto_baseline: v }))}
          label="Auto-baseline"
          description="Automatically save baseline if none exists for this step"
        />
      </div>

      <div className="divider" />

      {/* Ignore regions section */}
      <div className="space-y-2.5">
        <div className="flex items-center justify-between">
          <span className="section-label">Ignore Regions</span>
          <button className="btn-ghost py-0.5 px-2 text-[11px] gap-1" onClick={addRegion}>
            <Plus size={11} />
            Add Region
          </button>
        </div>

        {/* Quick presets */}
        <div className="flex gap-1.5 flex-wrap">
          {PREDEFINED_REGIONS.map((r) => {
            const already = (config.ignore_regions ?? []).some((x) => x.label === r.label);
            return (
              <button
                key={r.label}
                className={`rounded-md border px-2 py-0.5 text-[11px] transition-colors ${
                  already
                    ? "border-accent/30 bg-accent/10 text-accent"
                    : "border-surface-border text-ink-muted hover:border-accent/40 hover:text-ink-secondary"
                }`}
                onClick={() => addPredefinedRegion(r)}
                disabled={already}
              >
                {r.label}
              </button>
            );
          })}
        </div>

        {config.ignore_regions.length === 0 && (
          <p className="text-[11px] text-ink-faint italic">No ignore regions configured.</p>
        )}

        <div className="space-y-2">
          {config.ignore_regions.map((region, idx) => (
            <div
              key={idx}
              className="rounded-lg border border-surface-border bg-surface-hover p-2.5 space-y-2"
            >
              <div className="flex items-center gap-2">
                <input
                  className="input flex-1 text-[12px] py-1 px-2"
                  placeholder="Label (e.g. status_bar)"
                  value={region.label}
                  onChange={(e) => updateRegion(idx, { label: e.target.value })}
                />
                <button
                  className="btn-icon text-ink-faint hover:text-danger-text"
                  onClick={() => removeRegion(idx)}
                  aria-label="Remove region"
                >
                  <X size={13} />
                </button>
              </div>
              <div className="grid grid-cols-4 gap-1.5">
                {(["x", "y", "width", "height"] as const).map((field) => (
                  <div key={field}>
                    <label className="block text-[10px] text-ink-faint mb-0.5 uppercase tracking-wide">
                      {field}
                    </label>
                    <input
                      type="number"
                      className="input w-full text-[12px] py-1 px-2"
                      value={region[field]}
                      onChange={(e) => updateRegion(idx, { [field]: parseInt(e.target.value, 10) || 0 })}
                    />
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="divider" />

      {/* Save config */}
      <div className="flex items-center justify-end gap-2">
        {saveError && <span className="text-[11px] text-danger-text flex-1 truncate">{saveError}</span>}
        {saveSuccess && <span className="text-[11px] text-accent-hover flex-1">Saved!</span>}
        <button className="btn-primary py-1.5 px-3 text-xs" onClick={handleSave} disabled={saving}>
          {saving ? "Saving…" : "Save Config"}
        </button>
      </div>

      <div className="divider" />

      {/* Baselines section */}
      <div className="space-y-2.5">
        <div className="flex items-center justify-between">
          <span className="section-label">Baselines</span>
          <button className="btn-icon" onClick={loadBaselines} aria-label="Refresh baselines" title="Refresh">
            <RefreshCw size={12} className={loadingBaselines ? "animate-spin" : ""} />
          </button>
        </div>

        {loadingBaselines ? (
          <p className="text-[12px] text-ink-muted">Loading…</p>
        ) : baselines.length === 0 ? (
          <p className="text-[11px] text-ink-faint italic">No baselines stored.</p>
        ) : (
          <div className="space-y-0.5">
            {baselines.map((key) => (
              <div
                key={key}
                className="flex items-center gap-2 rounded-lg px-2.5 py-1.5 hover:bg-surface-hover transition-colors group"
              >
                <span className="flex-1 truncate text-[12px] font-mono text-ink-secondary" title={key}>
                  {key}
                </span>
                <button
                  className="btn-icon opacity-0 group-hover:opacity-100 transition-opacity text-ink-faint hover:text-danger-text"
                  onClick={() => handleDeleteBaseline(key)}
                  aria-label={`Delete baseline ${key}`}
                  title="Delete baseline"
                >
                  <Trash2 size={12} />
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
