import { json } from "@/shared/api/client";
import type { DiagnosticCheck, DiagnosticsResponse } from "@/shared/types";

export function fetchDiagnostics(): Promise<DiagnosticsResponse> {
  return json<DiagnosticsResponse>("/api/diagnostics");
}

export function canLaunch(checks: DiagnosticCheck[]): boolean {
  return !checks.some((c) => c.required && c.status === "error");
}
