import type { UxFinding } from "@/shared/types";

const ENABLED_KEY = "choreo-desktop-ux-alerts";

export type DesktopAlertPermission = NotificationPermission | "unsupported";

export function desktopAlertsSupported(): boolean {
  return typeof window !== "undefined" && "Notification" in window;
}

export function desktopAlertsEnabled(): boolean {
  try {
    return localStorage.getItem(ENABLED_KEY) !== "false";
  } catch {
    return true;
  }
}

export function setDesktopAlertsEnabled(enabled: boolean) {
  localStorage.setItem(ENABLED_KEY, enabled ? "true" : "false");
}

export function getDesktopAlertPermission(): DesktopAlertPermission {
  if (!desktopAlertsSupported()) return "unsupported";
  return Notification.permission;
}

/** Must be called from a user gesture (click) for the prompt to appear. */
export async function requestDesktopAlertPermission(): Promise<boolean> {
  if (!desktopAlertsSupported()) return false;
  if (Notification.permission === "granted") return true;
  if (Notification.permission === "denied") return false;
  const result = await Notification.requestPermission();
  return result === "granted";
}

export function sendTestDesktopNotification(): boolean {
  if (!desktopAlertsSupported() || Notification.permission !== "granted") return false;
  if (!desktopAlertsEnabled()) return false;
  try {
    const n = new Notification("Choreo App tester", {
      body: "Desktop alerts are on — you'll get these when critical bugs are found.",
      tag: "choreo-test",
    });
    n.onclick = () => {
      window.focus();
      n.close();
    };
    return true;
  } catch {
    return false;
  }
}

export function showUxFindingDesktopNotification(finding: UxFinding): boolean {
  if (!desktopAlertsSupported()) return false;
  if (!desktopAlertsEnabled()) return false;
  if (Notification.permission !== "granted") return false;
  if (finding.severity !== "blocker" && finding.severity !== "major") return false;

  const critical = finding.severity === "blocker";
  const title = critical
    ? `Critical bug · ${finding.category || "App tester"}`
    : `Problem found · ${finding.category || "App tester"}`;
  const bodyParts = [finding.description];
  if (finding.screen) bodyParts.push(`Screen: ${finding.screen}`);
  const body = bodyParts.join("\n").slice(0, 240);

  try {
    const n = new Notification(title, {
      body,
      tag: `ux-finding-${finding.id}`,
      requireInteraction: critical,
    });
    n.onclick = () => {
      window.focus();
      n.close();
    };
    return true;
  } catch {
    return false;
  }
}
