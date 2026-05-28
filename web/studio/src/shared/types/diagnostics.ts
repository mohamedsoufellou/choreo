import type { DiagnosticAVD } from "./device";

export type DiagnosticStatus = "ok" | "warn" | "error" | "info";

export interface DiagnosticCheck {
  id: string;
  label: string;
  status: DiagnosticStatus;
  detail?: string;
  hint?: string;
  required: boolean;
}

export interface DiagnosticSim {
  udid: string;
  name: string;
  runtime: string;
  state: string;
}

export interface DiagnosticDevice {
  id: string;
  name: string;
  platform: string;
  state: string;
  type: string;
}

export interface DiagnosticsResponse {
  checks: DiagnosticCheck[];
  devices: DiagnosticDevice[];
  avds: DiagnosticAVD[];
  simulators: DiagnosticSim[];
  generatedAt: string;
  platform: string;
}
