import { json } from "@/shared/api/client";

export interface VRConfig {
  enabled: boolean;
  threshold: number;
  fail_on_diff: boolean;
  auto_baseline: boolean;
  ignore_regions: Array<{ x: number; y: number; width: number; height: number; label: string }>;
}

export function fetchBaselines(): Promise<string[]> {
  return json<{ baselines: string[] }>("/api/baselines").then((v) => v.baselines ?? []);
}

export function updateBaseline(key: string, screenshotPath: string): Promise<void> {
  return json("/api/baselines/update", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ key, screenshot_path: screenshotPath }),
  });
}

export function deleteBaseline(key: string): Promise<void> {
  return json("/api/baselines", {
    method: "DELETE",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ key }),
  });
}

export function fetchVisualRegressionConfig(): Promise<VRConfig> {
  return json<VRConfig>("/api/visual-regression/config").then((cfg) => ({
    ...cfg,
    ignore_regions: cfg.ignore_regions ?? [],
  }));
}

export function saveVisualRegressionConfig(cfg: VRConfig): Promise<VRConfig> {
  return json<VRConfig>("/api/visual-regression/config", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(cfg),
  });
}
