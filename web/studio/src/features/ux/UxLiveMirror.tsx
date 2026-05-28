import { useEffect, useRef, useState } from "react";
import { Loader2, Smartphone, Sparkles } from "lucide-react";
import { useScreenMirror } from "@/features/device/hooks/useScreenMirror";
import type { AgentIntent, BotMark, PlatformInfo } from "@/shared/types";

interface Props {
  attached: boolean;
  platformInfo: PlatformInfo | null;
  streaming: boolean;
  liveStatus?: string;
  lastStepDesc?: string;
  marks: BotMark[];
  pendingIntent?: AgentIntent | null;
  mirrorPhase?: "thinking" | "reading" | "acting" | "steer";
  /** When true, mirror grows to fill its container (used in the arena view). */
  fill?: boolean;
}

export function UxLiveMirror({
  attached,
  platformInfo,
  streaming,
  liveStatus,
  lastStepDesc,
  marks,
  pendingIntent,
  mirrorPhase = "thinking",
  fill = false,
}: Props) {
  const fpsLabelRef = useRef<HTMLSpanElement>(null);
  const { canvasRef, aspect } = useScreenMirror(attached, platformInfo, fpsLabelRef);

  const [thinkingDot, setThinkingDot] = useState(0);
  useEffect(() => {
    if (!streaming) return;
    const id = window.setInterval(() => setThinkingDot((n) => (n + 1) % 4), 400);
    return () => window.clearInterval(id);
  }, [streaming]);

  const dots = ".".repeat(thinkingDot);
  const statusText =
    liveStatus ||
    (streaming
      ? mirrorPhase === "reading"
        ? "Reading screen…"
        : mirrorPhase === "acting" && pendingIntent?.target
          ? `Next: ${pendingIntent.target}`
          : `Thinking${dots}`
      : attached
        ? "Idle"
        : "");

  const w = platformInfo?.screenWidth ?? 0;
  const h = platformInfo?.screenHeight ?? 0;
  const pendingXPct =
    pendingIntent?.x != null && pendingIntent.y != null && w > 0 && h > 0
      ? (pendingIntent.x / w) * 100
      : null;
  const pendingYPct =
    pendingIntent?.x != null && pendingIntent.y != null && h > 0 ? (pendingIntent.y / h) * 100 : null;

  if (!attached) {
    return (
      <div className="relative flex h-full w-full flex-col items-center justify-center gap-3 text-ink-muted">
        <div className="flex h-16 w-16 items-center justify-center rounded-3xl bg-surface-raised ring-1 ring-surface-border">
          <Smartphone size={28} strokeWidth={1.5} />
        </div>
        <p className="text-sm font-medium text-ink-secondary">No device attached</p>
        <p className="max-w-[260px] text-center text-[12px] leading-relaxed text-ink-muted">
          Connect a phone or simulator from the sidebar to start watching the bot drive your app live.
        </p>
      </div>
    );
  }

  const frameStyle = fill
    ? { aspectRatio: aspect, maxHeight: "100%", maxWidth: "100%" }
    : { aspectRatio: aspect, maxHeight: "calc(100vh - 280px)" };
  const frameClass = fill ? "relative h-full max-w-[460px]" : "relative w-full max-w-[300px]";

  return (
    <div className="relative flex h-full w-full flex-col items-center justify-center gap-2 px-2">
      <div className={frameClass} style={frameStyle}>
        {streaming && (
          <div
            className="pointer-events-none absolute -inset-2 rounded-[2.6rem] opacity-70 transition-opacity duration-500"
            style={{
              background:
                mirrorPhase === "acting"
                  ? "radial-gradient(closest-side, rgba(55,148,255,0.42), rgba(55,148,255,0) 70%)"
                  : mirrorPhase === "reading"
                    ? "radial-gradient(closest-side, rgba(120,200,255,0.28), rgba(55,148,255,0) 70%)"
                    : "radial-gradient(closest-side, rgba(55,148,255,0.32), rgba(55,148,255,0) 70%)",
              filter: "blur(8px)",
            }}
          />
        )}

        <div
          className="absolute inset-0 rounded-[2rem] pointer-events-none"
          style={{
            boxShadow:
              "0 0 0 1px rgba(255,255,255,0.06), 0 32px 80px rgba(0,0,0,0.65), 0 8px 24px rgba(0,0,0,0.45)",
          }}
        />

        <canvas
          ref={canvasRef}
          aria-label="Live device mirror"
          className="h-full w-full rounded-[2rem] bg-black object-contain pointer-events-none select-none"
        />

        <div className="pointer-events-none absolute inset-0 overflow-hidden rounded-[2rem]">
          {streaming && mirrorPhase === "reading" && <span className="bot-scan-line" aria-hidden />}

          {pendingXPct != null && pendingYPct != null && mirrorPhase === "acting" && (
            <>
              <span
                className="bot-pending-ring"
                style={{ left: `${pendingXPct}%`, top: `${pendingYPct}%` }}
              />
              {pendingIntent?.target && (
                <span
                  className="bot-pending-label"
                  style={{ left: `${pendingXPct}%`, top: `${pendingYPct}%` }}
                >
                  {pendingIntent.target}
                </span>
              )}
            </>
          )}

          {pendingIntent?.intent === "back" && mirrorPhase === "acting" && (
            <span className="bot-back-hint" aria-hidden>
              ← Back
            </span>
          )}

          {marks.map((m) => {
            if (m.kind === "swipe" && m.endXPct != null && m.endYPct != null) {
              const dx = m.endXPct - m.xPct;
              const dy = m.endYPct - m.yPct;
              const lenPct = Math.sqrt(dx * dx + dy * dy);
              const angleDeg = (Math.atan2(dy, dx) * 180) / Math.PI;
              return (
                <span
                  key={m.id}
                  className="bot-swipe"
                  style={{
                    left: `${m.xPct}%`,
                    top: `${m.yPct}%`,
                    width: `${lenPct}%`,
                    transform: `rotate(${angleDeg}deg)`,
                  }}
                />
              );
            }
            return <span key={m.id} className="bot-tap" style={{ left: `${m.xPct}%`, top: `${m.yPct}%` }} />;
          })}
        </div>

        {streaming && (
          <div className="absolute left-1/2 top-3 -translate-x-1/2 z-10">
            <div className="flex items-center gap-2 rounded-full border border-accent/30 bg-black/70 px-3 py-1 backdrop-blur-md shadow-lg">
              <span className="h-1.5 w-1.5 rounded-full bg-accent-hover bot-breathing-dot" />
              <span className="text-[11px] font-medium text-white/90 truncate max-w-[200px]">
                {statusText}
              </span>
            </div>
          </div>
        )}

        {streaming && lastStepDesc && (
          <div className="absolute inset-x-3 bottom-3 z-10 fade-in" key={lastStepDesc}>
            <div className="flex items-center gap-2 rounded-xl border border-surface-border bg-black/75 px-3 py-2 backdrop-blur-md shadow-lg">
              <Sparkles size={12} className="shrink-0 text-accent-hover" />
              <span className="truncate text-[11px] font-medium text-white/90">{lastStepDesc}</span>
            </div>
          </div>
        )}

        <span
          ref={fpsLabelRef}
          className="absolute right-2 top-2 rounded-md bg-black/50 px-1.5 py-0.5 font-mono text-[9px] text-white/60 ring-1 ring-white/10 pointer-events-none"
        >
          — fps
        </span>
      </div>

      {!streaming && (
        <div className="flex items-center gap-1.5 text-[11px] text-ink-muted">
          <span className="h-1.5 w-1.5 rounded-full bg-success-text" />
          Live mirror — start a test to watch the bot drive
        </div>
      )}
      {streaming && !lastStepDesc && !liveStatus && (
        <div className="flex items-center gap-1.5 text-[11px] text-ink-muted">
          <Loader2 size={11} className="animate-spin" />
          Warming up…
        </div>
      )}
    </div>
  );
}

export type { BotMark };
