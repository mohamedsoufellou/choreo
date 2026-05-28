import { BellRing, Monitor } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import {
  desktopAlertsEnabled,
  desktopAlertsSupported,
  getDesktopAlertPermission,
  requestDesktopAlertPermission,
  sendTestDesktopNotification,
  setDesktopAlertsEnabled,
  type DesktopAlertPermission,
} from "@/features/ux/lib/desktopNotifications";

export function DesktopAlertSettings() {
  const [permission, setPermission] = useState<DesktopAlertPermission>("default");
  const [enabled, setEnabled] = useState(desktopAlertsEnabled);
  const [feedback, setFeedback] = useState("");

  const refresh = useCallback(() => {
    setPermission(getDesktopAlertPermission());
    setEnabled(desktopAlertsEnabled());
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  if (!desktopAlertsSupported()) {
    return (
      <div className="rounded-lg border border-surface-border bg-surface-hover px-3 py-2.5 text-[12px] text-ink-muted">
        Desktop alerts need a browser that supports the Notification API.
      </div>
    );
  }

  const handleEnable = async () => {
    setFeedback("");
    const ok = await requestDesktopAlertPermission();
    refresh();
    if (ok) {
      setFeedback("Desktop alerts enabled.");
    } else if (Notification.permission === "denied") {
      setFeedback("Blocked in browser settings — allow notifications for this site.");
    }
  };

  const handleTest = () => {
    setFeedback("");
    if (sendTestDesktopNotification()) {
      setFeedback("Test notification sent — check the macOS notification center.");
    } else if (permission !== "granted") {
      setFeedback("Allow desktop alerts first.");
    } else {
      setFeedback("Could not send test notification.");
    }
  };

  return (
    <div className="space-y-3 rounded-lg border border-surface-border bg-surface-raised/40 p-3">
      <div className="flex items-start gap-2.5">
        <Monitor size={16} className="mt-0.5 shrink-0 text-ink-muted" />
        <div className="min-w-0 flex-1">
          <p className="text-[13px] font-medium text-ink">Desktop alerts (App tester)</p>
          <p className="mt-0.5 text-[11px] text-ink-muted leading-relaxed">
            Native macOS / system notifications when a critical bug or major problem is found during a test
            run.
          </p>
        </div>
      </div>

      <div className="flex items-center justify-between gap-3">
        <span className="text-[12px] text-ink-secondary">Show desktop alerts</span>
        <button
          type="button"
          role="switch"
          aria-checked={enabled}
          onClick={() => {
            const next = !enabled;
            setDesktopAlertsEnabled(next);
            setEnabled(next);
          }}
          className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors ${
            enabled ? "bg-accent" : "bg-surface-border"
          }`}
        >
          <span
            className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow transition-transform ${
              enabled ? "translate-x-[18px]" : "translate-x-[3px]"
            }`}
          />
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {permission !== "granted" ? (
          <button
            type="button"
            className="btn-primary py-1.5 px-3 text-xs gap-1.5"
            onClick={() => void handleEnable()}
          >
            <BellRing size={13} />
            Allow desktop alerts
          </button>
        ) : (
          <span className="rounded-full bg-success-muted px-2 py-0.5 text-[10px] font-medium text-success-text">
            Allowed
          </span>
        )}
        <button
          type="button"
          className="btn-ghost py-1.5 px-3 text-xs"
          onClick={handleTest}
          disabled={permission !== "granted" || !enabled}
        >
          Send test
        </button>
      </div>

      {permission === "denied" && (
        <p className="text-[11px] text-warning-text">
          Notifications are blocked. In Safari/Chrome: site settings → Notifications → Allow for localhost.
        </p>
      )}
      {feedback && <p className="text-[11px] text-ink-muted">{feedback}</p>}
    </div>
  );
}
