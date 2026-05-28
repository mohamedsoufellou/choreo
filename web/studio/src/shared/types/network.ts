export interface NetworkEntry {
  id: string;
  method: string;
  url: string;
  status?: number;
  statusText?: string;
  resourceType?: string;
  requestHeaders?: Record<string, string>;
  responseHeaders?: Record<string, string>;
  requestBody?: string;
  responseBody?: string;
  startedAt: number;
  durationMs?: number;
  failed?: boolean;
  errorText?: string;
  findingCounts?: Record<string, number>;
}

export type SecuritySeverity = "info" | "low" | "medium" | "high" | "critical";

export interface SecurityFinding {
  id: string;
  requestId: string;
  severity: SecuritySeverity;
  category: string;
  title: string;
  detail: string;
  evidence?: string;
  remediation?: string;
  tier: number;
  createdAt: number;
}

export interface NetworkCertStatus {
  simulatorInstalled: boolean;
  macTrusted: boolean;
  macInstallError?: string;
  simInstallError?: string;
}

export interface MacProxyStatus {
  enabled: boolean;
  service?: string;
  host?: string;
  port?: number;
}

export interface NetworkProxyInfo {
  host: string;
  port: number;
  localHost: string;
  localPort: number;
  certUrl: string;
  running: boolean;
  mitmEnabled: boolean;
  setupHint?: string;
  simulatorUsesMacNetwork?: boolean;
  macProxy?: MacProxyStatus;
  cert?: NetworkCertStatus;
}

export interface NetworkSnapshot {
  supported: boolean;
  entries: NetworkEntry[];
  proxy?: NetworkProxyInfo;
}
