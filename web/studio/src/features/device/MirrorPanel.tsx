import { useCallback, useRef, useState } from "react";
import { Circle, Smartphone } from "lucide-react";
import { deviceAction, setDiscoveryRecording } from "@/features/device/api";
import { useScreenMirror } from "@/features/device/hooks/useScreenMirror";
import type { PlatformInfo } from "@/shared/types";

interface Props {
  attached: boolean;
  platformInfo: PlatformInfo | null;
  appId: string;
  discoveryRecording: boolean;
  onDiscoveryRecordingChange: (enabled: boolean) => void;
}

interface Ripple {
  id: number;
  x: number;
  y: number;
}

async function sendTap(x: number, y: number): Promise<void> {
  const res = await fetch("/api/tap", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ x: Math.round(x), y: Math.round(y) }),
  });
  if (!res.ok) {
    throw new Error(`Tap failed: ${res.status} ${res.statusText}`);
  }
}

export function MirrorPanel({
  attached,
  platformInfo,
  appId,
  discoveryRecording,
  onDiscoveryRecordingChange,
}: Props) {
  const fpsLabelRef = useRef<HTMLSpanElement>(null);
  const { canvasRef, aspect } = useScreenMirror(attached, platformInfo, fpsLabelRef);
  const dragStart = useRef<{ x: number; y: number; moved: boolean } | null>(null);
  const [ripples, setRipples] = useState<Ripple[]>([]);
  const [recordBusy, setRecordBusy] = useState(false);
  const rippleIdRef = useRef(0);

  const resolvedAppId = appId || platformInfo?.appId || "";

  const toDeviceCoords = useCallback(
    (clientX: number, clientY: number) => {
      const canvas = canvasRef.current;
      if (!canvas) return null;
      const rect = canvas.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) return null;
      const relX = (clientX - rect.left) / rect.width;
      const relY = (clientY - rect.top) / rect.height;
      const logicalW = platformInfo?.screenWidth ?? canvas.width;
      const logicalH = platformInfo?.screenHeight ?? canvas.height;
      return { x: relX * logicalW, y: relY * logicalH };
    },
    [canvasRef, platformInfo],
  );

  const addRipple = (clientX: number, clientY: number) => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const rect = canvas.getBoundingClientRect();
    const id = ++rippleIdRef.current;
    setRipples((prev) => [...prev, { id, x: clientX - rect.left, y: clientY - rect.top }]);
    setTimeout(() => setRipples((prev) => prev.filter((r) => r.id !== id)), 450);
  };

  const toggleRecording = async () => {
    if (!attached || recordBusy) return;
    const next = !discoveryRecording;
    setRecordBusy(true);
    try {
      await setDiscoveryRecording(next, resolvedAppId || undefined);
      onDiscoveryRecordingChange(next);
    } catch {
      // keep prior state on failure
    } finally {
      setRecordBusy(false);
    }
  };

  const handlePointerDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const pt = toDeviceCoords(e.clientX, e.clientY);
    if (pt) dragStart.current = { x: pt.x, y: pt.y, moved: false };
    e.currentTarget.setPointerCapture(e.pointerId);
  };

  const handlePointerMove = () => {
    if (dragStart.current) dragStart.current.moved = true;
  };

  const handlePointerUp = async (e: React.PointerEvent<HTMLCanvasElement>) => {
    const start = dragStart.current;
    dragStart.current = null;
    if (!attached) return;

    if (!start?.moved) {
      const pt = toDeviceCoords(e.clientX, e.clientY);
      if (pt) {
        addRipple(e.clientX, e.clientY);
        sendTap(pt.x, pt.y).catch(() => {
          // Silent fail — tap may arrive late after detach
        });
      }
      return;
    }

    const end = toDeviceCoords(e.clientX, e.clientY);
    if (!end) return;
    // Increased threshold to 40px to avoid accidental swipes on scroll-heavy screens
    if (Math.hypot(end.x - start.x, end.y - start.y) < 40) return;
    await deviceAction({
      action: "swipe_coords",
      startX: start.x,
      startY: start.y,
      endX: end.x,
      endY: end.y,
    });
  };

  return (
    <div className="flex h-full flex-col items-center justify-center relative">
      {attached ? (
        <div
          className="relative w-full max-w-[340px]"
          style={{ aspectRatio: aspect, maxHeight: "calc(100vh - 120px)" }}
        >
          <div
            className="absolute inset-0 rounded-[2rem] pointer-events-none"
            style={{
              boxShadow:
                "0 0 0 1px rgba(255,255,255,0.06), 0 32px 80px rgba(0,0,0,0.65), 0 8px 24px rgba(0,0,0,0.45)",
            }}
          />
          <button
            type="button"
            onClick={() => void toggleRecording()}
            disabled={recordBusy}
            data-tooltip={discoveryRecording ? "Stop recording discovery" : "Record app discovery"}
            className={`absolute left-3 top-3 z-10 flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[10px] font-medium ring-1 transition-colors ${
              discoveryRecording
                ? "bg-danger-muted text-danger-text ring-danger/30 hover:bg-danger/20"
                : "bg-surface-raised/90 text-ink-secondary ring-surface-border hover:bg-surface-hover"
            }`}
          >
            <Circle
              size={10}
              className={
                discoveryRecording ? "fill-danger-text text-danger-text animate-pulse" : "text-ink-muted"
              }
            />
            {discoveryRecording ? "Recording" : "Record"}
          </button>
          <canvas
            ref={canvasRef}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={handlePointerUp}
            aria-label="Device screen — tap to interact, drag to swipe"
            className="h-full w-full cursor-pointer rounded-[2rem] bg-black object-contain touch-none select-none"
          />
          {ripples.map((r) => (
            <span key={r.id} className="tap-ripple" style={{ left: r.x, top: r.y }} />
          ))}
          <span
            ref={fpsLabelRef}
            className="absolute bottom-3 right-3 rounded-md bg-surface-raised/90 px-2 py-0.5 font-mono text-[10px] text-ink-muted ring-1 ring-surface-border pointer-events-none"
          >
            — fps
          </span>
        </div>
      ) : (
        <div className="flex flex-col items-center gap-4 text-ink-muted">
          <Smartphone size={56} strokeWidth={1} />
          <p className="text-sm">Connect a device to see the live mirror</p>
        </div>
      )}
    </div>
  );
}
