import type { AgentToolActivity } from "@/shared/types";

export function toolLabel(tool: Pick<AgentToolActivity, "name" | "input">): string {
  const input = (tool.input ?? {}) as Record<string, string | undefined>;
  const inputAny = (tool.input ?? {}) as Record<string, unknown>;
  switch (tool.name) {
    case "list_flows":
      return "Listing flows in workspace";
    case "read_flow":
      return `Reading ${basename(input.path ?? "flow")}`;
    case "write_flow":
      return `Editing ${basename(input.path ?? "flow")}`;
    case "create_flow":
      return `Creating flows/${input.name ?? "flow"}.yaml`;
    case "validate_flow":
      return "Validating YAML";
    case "get_device_context":
      return "Reading device & app context";
    case "get_app_map":
      return "Loading app discovery map";
    case "get_app_profile":
      return "Loading app profile";
    case "observe_screen":
      return inputAny.force === true ? "Looking at screen (forced)" : "Looking at screen";
    case "perform_step":
      return performStepLabel(input);
    case "get_recorded_steps":
      return "Reading recorded steps";
    case "get_ui_tree":
      return "Inspecting on-screen UI";
    case "run_flow":
      return `Running ${basename(input.flow ?? input.path ?? "flow")}`;
    case "stop_run":
      return "Stopping run";
    default:
      return tool.name.replace(/_/g, " ");
  }
}

export function toolResultDetail(tool: AgentToolActivity): string | undefined {
  if (tool.status === "running") return undefined;
  const result = (tool.result ?? {}) as Record<string, unknown>;
  if (tool.status === "error") {
    return typeof result.error === "string" ? result.error : "Failed";
  }
  switch (tool.name) {
    case "list_flows":
      return typeof result.count === "number" ? `${result.count} flow(s) found` : undefined;
    case "read_flow":
      return typeof result.path === "string" ? `Loaded ${basename(result.path)}` : undefined;
    case "write_flow":
    case "create_flow":
      return typeof result.path === "string"
        ? result.created
          ? `Created ${basename(String(result.path))}`
          : `Saved ${basename(String(result.path))}`
        : "Saved to disk";
    case "validate_flow":
      return result.valid === true ? "Valid YAML" : "Invalid YAML";
    case "get_app_map": {
      const summary = result.summary;
      if (typeof summary === "string") return truncate(summary, 100);
      return result.cached ? "App map loaded" : "No cached discovery yet";
    }
    case "get_app_profile": {
      if (result.hasManualProfile === true) return "Manual app brief loaded";
      const summary = result.summary;
      return typeof summary === "string" ? truncate(summary, 100) : "Discovery snapshot only";
    }
    case "observe_screen": {
      if (result.fromCache === true) return "Known screen (cached, no screenshot)";
      const summary = result.summary;
      return typeof summary === "string" ? truncate(summary, 80) : "Screen captured";
    }
    case "perform_step": {
      const step = result.step;
      if (typeof step === "string") return result.success === false ? `Failed: ${step}` : step;
      return result.success === false ? "Step failed" : "Step executed";
    }
    case "get_recorded_steps":
      return typeof result.count === "number" ? `${result.count} step(s) recorded` : undefined;
    case "get_ui_tree":
      return typeof result.summary === "string" ? truncate(result.summary, 80) : "UI snapshot ready";
    case "get_device_context":
      return "Context loaded";
    case "run_flow": {
      const status = result.status;
      if (status === "cancelled") return "Run skipped";
      if (status === "timeout") return "Confirmation timed out";
      if (status === "passed") return "All steps passed";
      if (status === "failed") return typeof result.error === "string" ? result.error : "Run failed";
      const steps = result.steps;
      if (Array.isArray(steps)) return `${steps.length} step(s) executed`;
      return undefined;
    }
    default:
      return undefined;
  }
}

function basename(path: string): string {
  const parts = path.split(/[/\\]/);
  return parts[parts.length - 1] || path;
}

function truncate(text: string, max: number): string {
  const oneLine = text.replace(/\s+/g, " ").trim();
  return oneLine.length <= max ? oneLine : `${oneLine.slice(0, max - 1)}…`;
}

function performStepLabel(input?: unknown): string {
  const yaml = (input as Record<string, string | undefined>)?.yaml;
  if (!yaml) return "Performing step on device";
  const oneLine = yaml.replace(/\s+/g, " ").trim();
  return oneLine.length <= 60 ? oneLine : `${oneLine.slice(0, 59)}…`;
}

export function toolIconName(name: string): string {
  switch (name) {
    case "create_flow":
    case "write_flow":
      return "file-edit";
    case "read_flow":
    case "list_flows":
      return "file-search";
    case "validate_flow":
      return "check";
    case "get_device_context":
      return "smartphone";
    case "get_app_map":
      return "map";
    case "get_app_profile":
      return "book-open";
    case "observe_screen":
      return "scan-eye";
    case "perform_step":
      return "mouse-pointer-click";
    case "get_recorded_steps":
      return "list-ordered";
    case "get_ui_tree":
      return "scan-eye";
    case "run_flow":
      return "play";
    case "stop_run":
      return "square";
    default:
      return "wrench";
  }
}
