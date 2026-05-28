import { Bell, CheckCircle, XCircle } from "lucide-react";
import { useEffect, useState } from "react";
import {
  fetchNotificationConfig,
  saveNotificationConfig,
  sendTestNotification,
} from "@/features/settings/api";
import type { NotificationConfig } from "@/shared/types";
import { DesktopAlertSettings } from "./DesktopAlertSettings";

const DEFAULT_CONFIG: NotificationConfig = {
  enabled: false,
  notify_on_success: true,
  notify_on_failure: true,
  slack_webhook_url: "",
  teams_webhook_url: "",
};

interface Props {
  onClose?: () => void;
}

export function NotificationSettings({ onClose }: Props) {
  const [config, setConfig] = useState<NotificationConfig>(DEFAULT_CONFIG);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [feedback, setFeedback] = useState<{ type: "success" | "error"; message: string } | null>(null);

  useEffect(() => {
    fetchNotificationConfig()
      .then((cfg) => setConfig({ ...DEFAULT_CONFIG, ...cfg }))
      .catch(() => setConfig(DEFAULT_CONFIG))
      .finally(() => setLoading(false));
  }, []);

  const clearFeedback = () => setFeedback(null);

  const handleSave = async () => {
    setSaving(true);
    clearFeedback();
    try {
      const saved = await saveNotificationConfig(config);
      setConfig({ ...DEFAULT_CONFIG, ...saved });
      setFeedback({ type: "success", message: "Settings saved successfully." });
    } catch (e) {
      setFeedback({ type: "error", message: e instanceof Error ? e.message : "Failed to save settings." });
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async () => {
    setTesting(true);
    clearFeedback();
    try {
      await sendTestNotification();
      setFeedback({ type: "success", message: "Test notification sent! Check your Slack/Teams channel." });
    } catch (e) {
      setFeedback({
        type: "error",
        message: e instanceof Error ? e.message : "Failed to send test notification.",
      });
    } finally {
      setTesting(false);
    }
  };

  if (loading) {
    return <div className="flex items-center justify-center py-8 text-sm text-ink-muted">Loading…</div>;
  }

  const hasWebhook = config.slack_webhook_url?.trim() || config.teams_webhook_url?.trim();

  return (
    <div className="space-y-5">
      <DesktopAlertSettings />

      <div className="divider" />

      {/* Enable toggle */}
      <div className="flex items-center justify-between">
        <div>
          <p className="text-[13px] font-medium text-ink">Enable Notifications</p>
          <p className="text-[11px] text-ink-muted mt-0.5">Send run results to Slack or Teams webhooks</p>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={config.enabled}
          onClick={() => setConfig((c) => ({ ...c, enabled: !c.enabled }))}
          className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors duration-200 focus:outline-none ${
            config.enabled ? "bg-accent" : "bg-surface-border"
          }`}
        >
          <span
            className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow transition-transform duration-200 ${
              config.enabled ? "translate-x-[18px]" : "translate-x-[3px]"
            }`}
          />
        </button>
      </div>

      {/* Slack webhook */}
      <div>
        <label className="mb-1.5 block text-[12px] text-ink-secondary">Slack Webhook URL</label>
        <input
          type="url"
          className="input font-mono text-[12px]"
          placeholder="https://hooks.slack.com/services/T.../B.../..."
          value={config.slack_webhook_url ?? ""}
          onChange={(e) => setConfig((c) => ({ ...c, slack_webhook_url: e.target.value }))}
          autoComplete="off"
        />
      </div>

      {/* Teams webhook */}
      <div>
        <label className="mb-1.5 block text-[12px] text-ink-secondary">Microsoft Teams Webhook URL</label>
        <input
          type="url"
          className="input font-mono text-[12px]"
          placeholder="https://outlook.office.com/webhook/..."
          value={config.teams_webhook_url ?? ""}
          onChange={(e) => setConfig((c) => ({ ...c, teams_webhook_url: e.target.value }))}
          autoComplete="off"
        />
      </div>

      {/* Notify conditions */}
      <div>
        <p className="mb-2 text-[12px] text-ink-secondary">Notify when</p>
        <div className="space-y-2">
          <label className="flex cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              className="h-3.5 w-3.5 rounded border-surface-border accent-accent"
              checked={config.notify_on_success}
              onChange={(e) => setConfig((c) => ({ ...c, notify_on_success: e.target.checked }))}
            />
            <span className="text-[13px] text-ink">Test run passes</span>
          </label>
          <label className="flex cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              className="h-3.5 w-3.5 rounded border-surface-border accent-accent"
              checked={config.notify_on_failure}
              onChange={(e) => setConfig((c) => ({ ...c, notify_on_failure: e.target.checked }))}
            />
            <span className="text-[13px] text-ink">Test run fails</span>
          </label>
        </div>
      </div>

      {/* Feedback */}
      {feedback && (
        <div
          className={`flex items-start gap-2 rounded-lg border px-3 py-2 text-[12px] ${
            feedback.type === "success"
              ? "border-success/30 bg-success-muted text-success-text"
              : "border-danger/30 bg-danger-muted text-danger-text"
          }`}
        >
          {feedback.type === "success" ? (
            <CheckCircle size={13} className="mt-0.5 shrink-0" />
          ) : (
            <XCircle size={13} className="mt-0.5 shrink-0" />
          )}
          {feedback.message}
        </div>
      )}

      {/* Actions */}
      <div className="flex items-center justify-between gap-2 pt-1">
        <button
          className="btn-ghost py-1.5 px-3 text-xs disabled:opacity-50"
          onClick={handleTest}
          disabled={testing || !hasWebhook}
          title={!hasWebhook ? "Add a webhook URL first" : "Send a test notification"}
        >
          {testing ? "Sending…" : "Send Test"}
        </button>
        <div className="flex gap-2">
          {onClose && (
            <button className="btn-ghost py-1.5 px-3 text-xs" onClick={onClose}>
              Cancel
            </button>
          )}
          <button className="btn-primary py-1.5 px-3 text-xs" onClick={handleSave} disabled={saving}>
            {saving ? "Saving…" : "Save"}
          </button>
        </div>
      </div>
    </div>
  );
}

interface ModalProps {
  open: boolean;
  onClose: () => void;
}

export function NotificationSettingsModal({ open, onClose }: ModalProps) {
  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div className="panel w-full max-w-md p-5" onClick={(e) => e.stopPropagation()}>
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Bell size={16} className="text-ink-muted" />
            <h2 className="text-sm font-semibold text-ink">Notification Settings</h2>
          </div>
        </div>
        <NotificationSettings onClose={onClose} />
      </div>
    </div>
  );
}
