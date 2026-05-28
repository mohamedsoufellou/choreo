import { Settings, X, Bell } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { fetchSettings, saveSettings } from "@/features/settings/api";
import {
  ANTHROPIC_MODELS,
  CUSTOM_MODEL_VALUE,
  isFreeOpenRouterModel,
  isKnownOpenRouterModel,
  OPENROUTER_MODEL_GROUPS,
  openRouterModelNote,
} from "@/features/settings/models";
import type { StudioSettings } from "@/shared/types";
import { NotificationSettings } from "./NotificationSettings";

interface Props {
  open: boolean;
  onClose: () => void;
  onSaved?: (settings: StudioSettings) => void;
}

export function SettingsModal({ open, onClose, onSaved }: Props) {
  const [tab, setTab] = useState<"ai" | "notifications">("ai");
  const [settings, setSettings] = useState<StudioSettings | null>(null);
  const [apiKey, setApiKey] = useState("");
  const [provider, setProvider] = useState("openrouter");
  const [modelChoice, setModelChoice] = useState(OPENROUTER_MODEL_GROUPS[0].options[0].value);
  const [customModel, setCustomModel] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [clearKey, setClearKey] = useState(false);

  const effectiveModel =
    provider === "openrouter" && modelChoice === CUSTOM_MODEL_VALUE
      ? customModel.trim()
      : modelChoice;

  const selectedOpenRouterNote = useMemo(() => {
    if (provider !== "openrouter" || modelChoice === CUSTOM_MODEL_VALUE) return undefined;
    return openRouterModelNote(modelChoice);
  }, [provider, modelChoice]);

  useEffect(() => {
    if (!open) return;
    setError("");
    setApiKey("");
    setClearKey(false);
    fetchSettings()
      .then((s) => {
        setSettings(s);
        const nextProvider = s.provider || "openrouter";
        setProvider(nextProvider);
        const savedModel = s.model || OPENROUTER_MODEL_GROUPS[0].options[0].value;
        if (nextProvider === "openrouter") {
          if (isKnownOpenRouterModel(savedModel)) {
            setModelChoice(savedModel);
            setCustomModel("");
          } else {
            setModelChoice(CUSTOM_MODEL_VALUE);
            setCustomModel(savedModel);
          }
        } else {
          setModelChoice(
            ANTHROPIC_MODELS.some((opt) => opt.value === savedModel)
              ? savedModel
              : ANTHROPIC_MODELS[0].value,
          );
          setCustomModel("");
        }
      })
      .catch((e) => setError(e instanceof Error ? e.message : "Failed to load settings"));
  }, [open]);

  useEffect(() => {
    if (provider === "anthropic") {
      if (!ANTHROPIC_MODELS.some((opt) => opt.value === modelChoice)) {
        setModelChoice(ANTHROPIC_MODELS[0].value);
      }
      setCustomModel("");
    } else if (modelChoice !== CUSTOM_MODEL_VALUE && !isKnownOpenRouterModel(modelChoice)) {
      setModelChoice(OPENROUTER_MODEL_GROUPS[0].options[0].value);
    }
  }, [provider, modelChoice]);

  if (!open) return null;

  const handleSave = async () => {
    if (!effectiveModel) {
      setError("Choose a model or enter a custom OpenRouter model ID.");
      return;
    }
    setSaving(true);
    setError("");
    try {
      const body: {
        provider?: string;
        apiKey?: string;
        model?: string;
        clearApiKey?: boolean;
      } = { provider, model: effectiveModel };
      if (clearKey) {
        body.clearApiKey = true;
      } else if (apiKey.trim()) {
        body.apiKey = apiKey.trim();
      }
      const saved = await saveSettings(body);
      setSettings(saved);
      setApiKey("");
      setClearKey(false);
      onSaved?.(saved);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to save settings");
    } finally {
      setSaving(false);
    }
  };

  const apiKeyLabel = provider === "anthropic" ? "Anthropic API key" : "OpenRouter API key";
  const apiKeyPlaceholder = settings?.hasApiKey
    ? "•••••••••••••••• (configured — enter to replace)"
    : provider === "anthropic"
      ? "sk-ant-..."
      : "sk-or-...";

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div className="panel w-full max-w-md p-5" onClick={(e) => e.stopPropagation()}>
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Settings size={16} className="text-ink-muted" />
            <h2 className="text-sm font-semibold text-ink">Studio Settings</h2>
          </div>
          <button className="btn-icon" onClick={onClose} aria-label="Close">
            <X size={14} />
          </button>
        </div>

        {/* Tabs */}
        <div className="mb-4 flex gap-1 border-b border-surface-border">
          <button
            className={`flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium border-b-2 -mb-px transition-colors ${
              tab === "ai"
                ? "border-accent text-ink"
                : "border-transparent text-ink-muted hover:text-ink-secondary"
            }`}
            onClick={() => setTab("ai")}
          >
            <Settings size={12} />
            AI Model
          </button>
          <button
            className={`flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium border-b-2 -mb-px transition-colors ${
              tab === "notifications"
                ? "border-accent text-ink"
                : "border-transparent text-ink-muted hover:text-ink-secondary"
            }`}
            onClick={() => setTab("notifications")}
          >
            <Bell size={12} />
            Notifications
          </button>
        </div>

        <div className="space-y-4">
          {tab === "notifications" ? (
            <NotificationSettings onClose={onClose} />
          ) : (
            <>
              <div>
                <label className="mb-1.5 block text-xs text-ink-secondary">Provider</label>
                <select
                  className="input text-sm"
                  value={provider}
                  onChange={(e) => setProvider(e.target.value)}
                >
                  <option value="openrouter">OpenRouter</option>
                  <option value="anthropic">Anthropic</option>
                </select>
              </div>

              <div>
                <label className="mb-1.5 block text-xs text-ink-secondary">{apiKeyLabel}</label>
                <input
                  type="password"
                  className="input font-mono text-xs"
                  placeholder={apiKeyPlaceholder}
                  value={apiKey}
                  onChange={(e) => {
                    setApiKey(e.target.value);
                    setClearKey(false);
                  }}
                  autoComplete="off"
                />
                {settings?.hasApiKey && (
                  <div className="mt-2 flex items-center justify-between">
                    <span className="badge-accent text-2xs">API key configured</span>
                    <button
                      type="button"
                      className="text-2xs text-danger-text hover:text-danger"
                      onClick={() => {
                        setClearKey(true);
                        setApiKey("");
                      }}
                    >
                      {clearKey ? "Will remove on save" : "Remove key"}
                    </button>
                  </div>
                )}
                <p className="mt-1.5 text-2xs text-ink-muted">
                  Stored locally on the server in ~/.choreo/studio-settings.json. Never sent back to the
                  browser.
                </p>
              </div>

              <div>
                <label className="mb-1.5 block text-xs text-ink-secondary">Model</label>
                {provider === "openrouter" ? (
                  <>
                    <select
                      className="input text-sm"
                      value={modelChoice}
                      onChange={(e) => setModelChoice(e.target.value)}
                    >
                      {OPENROUTER_MODEL_GROUPS.map((group) => (
                        <optgroup key={group.label} label={group.label}>
                          {group.options.map((opt) => (
                            <option key={opt.value} value={opt.value}>
                              {opt.label}
                              {opt.note ? ` — ${opt.note}` : ""}
                            </option>
                          ))}
                        </optgroup>
                      ))}
                      <option value={CUSTOM_MODEL_VALUE}>Custom model ID…</option>
                    </select>
                    {modelChoice === CUSTOM_MODEL_VALUE && (
                      <input
                        className="input mt-2 font-mono text-xs"
                        placeholder="e.g. anthropic/claude-sonnet-4"
                        value={customModel}
                        onChange={(e) => setCustomModel(e.target.value)}
                        autoComplete="off"
                      />
                    )}
                    {selectedOpenRouterNote && (
                      <p className="mt-1.5 text-2xs text-ink-muted">{selectedOpenRouterNote}</p>
                    )}
                    {provider === "openrouter" &&
                      modelChoice !== CUSTOM_MODEL_VALUE &&
                      !isFreeOpenRouterModel(modelChoice) && (
                        <p className="mt-1.5 text-2xs text-ink-muted">
                          Paid models require OpenRouter credits. Choose a Free preset or add credits at
                          openrouter.ai.
                        </p>
                      )}
                    {modelChoice === CUSTOM_MODEL_VALUE && (
                      <p className="mt-1.5 text-2xs text-ink-muted">
                        Paste any model slug from{" "}
                        <a
                          href="https://openrouter.ai/models"
                          target="_blank"
                          rel="noreferrer"
                          className="text-accent hover:underline"
                        >
                          openrouter.ai/models
                        </a>
                        .
                      </p>
                    )}
                  </>
                ) : (
                  <select
                    className="input text-sm"
                    value={modelChoice}
                    onChange={(e) => setModelChoice(e.target.value)}
                  >
                    {ANTHROPIC_MODELS.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </select>
                )}
              </div>

              {error && (
                <p className="rounded-md border border-danger/30 bg-danger-muted px-3 py-2 text-xs text-danger-text">
                  {error}
                </p>
              )}
            </>
          )}
        </div>

        {tab === "ai" && (
          <div className="mt-5 flex justify-end gap-2">
            <button className="btn-ghost py-1.5 px-3 text-xs" onClick={onClose}>
              Cancel
            </button>
            <button className="btn-primary py-1.5 px-3 text-xs" onClick={handleSave} disabled={saving}>
              {saving ? "Saving…" : "Save"}
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
