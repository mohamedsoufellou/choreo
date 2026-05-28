import {
  Check,
  CheckCircle2,
  Eye,
  FilePenLine,
  FolderOpen,
  ListOrdered,
  Loader2,
  MousePointerClick,
  Play,
  ScanEye,
  Smartphone,
  Wrench,
  X,
} from "lucide-react";
import { toolLabel, toolResultDetail } from "@/features/agent/lib/agentActivity";
import type { AgentChatMessage } from "@/shared/types";

interface Props {
  message: AgentChatMessage;
  active: boolean;
}

function ToolIcon({ name }: { name: string }) {
  const cls = "shrink-0";
  const size = 12;
  switch (name) {
    case "create_flow":
    case "write_flow":
      return <FilePenLine size={size} className={cls} />;
    case "read_flow":
    case "list_flows":
      return <FolderOpen size={size} className={cls} />;
    case "validate_flow":
      return <CheckCircle2 size={size} className={cls} />;
    case "get_device_context":
      return <Smartphone size={size} className={cls} />;
    case "get_app_map":
      return <FolderOpen size={size} className={cls} />;
    case "observe_screen":
      return <ScanEye size={size} className={cls} />;
    case "perform_step":
      return <MousePointerClick size={size} className={cls} />;
    case "get_recorded_steps":
      return <ListOrdered size={size} className={cls} />;
    case "get_ui_tree":
      return <Eye size={size} className={cls} />;
    case "run_flow":
      return <Play size={size} className={cls} />;
    default:
      return <Wrench size={size} className={cls} />;
  }
}

function StatusIcon({ running }: { running: boolean }) {
  if (running) return <Loader2 size={12} className="shrink-0 animate-spin text-accent" />;
  return <Check size={12} className="shrink-0 text-success-text/80" />;
}

export function AgentActivityTimeline({ message, active }: Props) {
  const tools = message.tools ?? [];
  const files = message.fileActions ?? [];
  const recordedSteps = message.recordedSteps ?? [];
  const hasActivity =
    tools.length > 0 || files.length > 0 || recordedSteps.length > 0 || !!message.liveStatus;

  if (!hasActivity && !active) return null;

  return (
    <div className="rounded-lg border border-surface-border bg-surface/60 px-2.5 py-2 ring-1 ring-surface-border/50">
      <div className="mb-2 flex items-center gap-2 text-[10px] font-medium uppercase tracking-wide text-ink-muted">
        {active ? (
          <>
            <span className="relative flex h-2 w-2">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-accent/40 opacity-75" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-accent" />
            </span>
            Working
          </>
        ) : (
          <>Activity</>
        )}
      </div>

      <div className="space-y-1.5">
        {active && message.liveStatus && (
          <div className="flex items-start gap-2 rounded-md bg-accent-muted px-2 py-1.5 text-[11px] text-accent-hover">
            <Loader2 size={12} className="mt-0.5 shrink-0 animate-spin" />
            <span className="leading-4">{message.liveStatus}</span>
          </div>
        )}

        {tools.map((tool, i) => {
          const detail = toolResultDetail(tool);
          const isRunning = tool.status === "running";
          const isError = tool.status === "error";
          return (
            <div
              key={`${tool.name}-${i}`}
              className={`flex items-start gap-2 rounded-md px-2 py-1.5 text-[11px] ${
                isRunning
                  ? "bg-surface-hover text-ink-secondary"
                  : isError
                    ? "bg-danger-muted text-danger-text"
                    : "text-ink-muted"
              }`}
            >
              <div className="mt-0.5 flex h-4 w-4 items-center justify-center">
                {isRunning ? (
                  <Loader2 size={12} className="animate-spin text-accent" />
                ) : isError ? (
                  <X size={12} className="text-danger-text" />
                ) : (
                  <ToolIcon name={tool.name} />
                )}
              </div>
              <div className="min-w-0 flex-1">
                <p className="leading-4">{toolLabel(tool)}</p>
                {detail && <p className="mt-0.5 text-[10px] leading-4 text-ink-muted">{detail}</p>}
              </div>
            </div>
          );
        })}

        {files.map((path, i) => (
          <div
            key={`file-${path}-${i}`}
            className="flex items-start gap-2 rounded-md px-2 py-1.5 text-[11px] text-ink-muted"
          >
            <div className="mt-0.5">
              <StatusIcon running={false} />
            </div>
            <div>
              <p className="leading-4">Opened in editor</p>
              <p className="mt-0.5 text-[10px] leading-4 text-ink-muted">{path.split("/").pop() ?? path}</p>
            </div>
          </div>
        ))}

        {recordedSteps.length > 0 && (
          <div className="rounded-md border border-surface-border/80 bg-surface-raised/50 px-2 py-1.5 text-[10px] text-ink-muted">
            <p className="mb-1 font-medium uppercase tracking-wide text-ink-muted">Recorded steps</p>
            <ol className="list-decimal space-y-0.5 pl-4">
              {recordedSteps.map((step, i) => (
                <li key={`rec-${i}`} className="leading-4">
                  {step.desc || step.yaml}
                </li>
              ))}
            </ol>
          </div>
        )}
      </div>
    </div>
  );
}
