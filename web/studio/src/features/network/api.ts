import { json } from "@/shared/api/client";
import type { MacProxyStatus, NetworkProxyInfo, NetworkSnapshot } from "@/shared/types";

export function fetchNetworkSnapshot(): Promise<NetworkSnapshot> {
  return json<NetworkSnapshot>("/api/network").then((v) => v ?? { supported: false, entries: [] });
}

export function fetchNetworkProxyInfo(): Promise<NetworkProxyInfo> {
  return json<NetworkProxyInfo>("/api/network/proxy");
}

export function installNetworkProxyCert(): Promise<{
  status: string;
  message?: string;
  error?: string;
  details?: string;
}> {
  return json("/api/network/proxy/install-cert", { method: "POST" });
}

export function enableMacNetworkProxy(): Promise<{
  status: string;
  macProxy?: MacProxyStatus;
  error?: string;
}> {
  return json("/api/network/proxy/enable-mac", { method: "POST" });
}

export function setupIOSNetworkCapture(): Promise<{
  status: string;
  message?: string;
  steps?: string[];
  macProxy?: MacProxyStatus;
  cert?: import("@/shared/types").NetworkCertStatus;
  certError?: string;
  macCertError?: string;
  error?: string;
}> {
  return json("/api/network/proxy/setup-ios", { method: "POST" });
}

export function disableMacNetworkProxy(): Promise<{
  status: string;
  macProxy?: MacProxyStatus;
  error?: string;
}> {
  return json("/api/network/proxy/disable-mac", { method: "POST" });
}

export function clearNetworkLog(): Promise<void> {
  return json("/api/network/clear", { method: "POST" });
}
