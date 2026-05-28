import { json } from "@/shared/api/client";
import type { NotificationConfig, StudioSettings, StudioSettingsUpdate } from "@/shared/types";

export function fetchSettings(): Promise<StudioSettings> {
  return json<StudioSettings>("/api/settings");
}

export function saveSettings(body: StudioSettingsUpdate): Promise<StudioSettings> {
  return json("/api/settings", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

export function fetchNotificationConfig(): Promise<NotificationConfig> {
  return json<NotificationConfig>("/api/settings/notifications");
}

export function saveNotificationConfig(cfg: NotificationConfig): Promise<NotificationConfig> {
  return json<NotificationConfig>("/api/settings/notifications", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(cfg),
  });
}

export function sendTestNotification(): Promise<{ status: string }> {
  return json<{ status: string }>("/api/settings/notifications/test", { method: "POST" });
}
