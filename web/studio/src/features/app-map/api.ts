import { json } from "@/shared/api/client";
import type {
  AppMapCaptureResponse,
  AppMapDetailResponse,
  AppMapListResponse,
  AppProfile,
  AppProfileResponse,
} from "@/shared/types";

export function fetchAppMaps(): Promise<AppMapListResponse> {
  return json<AppMapListResponse>("/api/app-maps").then((v) => v ?? { maps: [], count: 0 });
}

export function fetchAppMap(appId: string): Promise<AppMapDetailResponse> {
  return json<AppMapDetailResponse>(`/api/app-maps?appId=${encodeURIComponent(appId)}`);
}

export function deleteAppMapCache(
  appId: string,
): Promise<{ status: string; appId: string; message?: string }> {
  return json(`/api/app-maps?appId=${encodeURIComponent(appId)}`, { method: "DELETE" });
}

export function fetchAppProfile(appId: string): Promise<AppProfileResponse> {
  return json<AppProfileResponse>(`/api/app-profile?appId=${encodeURIComponent(appId)}`);
}

export function saveAppProfile(appId: string, profile: AppProfile): Promise<AppProfileResponse> {
  return json<AppProfileResponse>(`/api/app-profile?appId=${encodeURIComponent(appId)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...profile, appId }),
  });
}

export function captureAppDiscovery(appId: string, action?: string): Promise<AppMapCaptureResponse> {
  return json("/api/app-map/capture", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ appId, action: action ?? "" }),
  });
}
