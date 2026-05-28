import { json } from "@/shared/api/client";
import type { ActionRequest, ActionResponse, DeviceSummary, PlatformInfo } from "@/shared/types";

export function fetchDevices(): Promise<DeviceSummary[]> {
  return json<DeviceSummary[]>("/api/devices").then((v) => v ?? []);
}

export function attachDevice(
  deviceId: string,
  platform: string,
  driver: string,
): Promise<{ platformInfo: PlatformInfo }> {
  return json("/api/attach", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ deviceId, platform, driver }),
  });
}

export function detachDevice(): Promise<void> {
  return json("/api/detach", { method: "POST" });
}

export function launchEmulator(avdName: string): Promise<{ serial: string }> {
  return json("/api/emulators/launch", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ avdName }),
  });
}

export function deviceAction(body: ActionRequest): Promise<ActionResponse> {
  return json("/api/action", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

export function setDiscoveryRecording(enabled: boolean, appId?: string): Promise<{ enabled: boolean }> {
  return json("/api/app-map/record", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ enabled, appId }),
  });
}
