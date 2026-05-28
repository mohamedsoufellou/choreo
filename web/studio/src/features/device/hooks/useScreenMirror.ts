import { type RefObject, useCallback, useEffect, useRef } from "react";
import type { PlatformInfo } from "@/shared/types";
import { wsURL } from "@/shared/api/client";

/**
 * Mirrors the attached device onto a canvas via WebSocket JPEG frames.
 * fpsLabelRef: optional DOM ref — FPS text is updated there without React state (critical for smooth mirror).
 */
export function useScreenMirror(
  attached: boolean,
  platformInfo: PlatformInfo | null,
  fpsLabelRef?: RefObject<HTMLSpanElement | null>,
) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const bitmapCtxRef = useRef<ImageBitmapRenderingContext | null>(null);
  /** latest complete decode id — drop superseded bitmaps */
  const latestDecodeIdRef = useRef(0);
  const fpsStampsRef = useRef<number[]>([]);

  const updateFpsLabel = useCallback(() => {
    const el = fpsLabelRef?.current;
    if (!el) return;
    const now = performance.now();
    const stamps = fpsStampsRef.current.filter((t) => now - t < 1000);
    fpsStampsRef.current = stamps;
    el.textContent = `${stamps.length} fps`;
  }, [fpsLabelRef]);

  useEffect(() => {
    if (!attached) {
      wsRef.current?.close();
      wsRef.current = null;
      bitmapCtxRef.current = null;
      fpsStampsRef.current = [];
      latestDecodeIdRef.current = 0;
      if (fpsLabelRef?.current) fpsLabelRef.current.textContent = "— fps";
      return;
    }

    const fpsInterval = fpsLabelRef ? window.setInterval(updateFpsLabel, 333) : 0;

    const ws = new WebSocket(wsURL("/ws/screen"));
    ws.binaryType = "arraybuffer";
    wsRef.current = ws;

    ws.onmessage = (ev) => {
      const canvas = canvasRef.current;
      if (!canvas || !(ev.data instanceof ArrayBuffer)) return;

      const id = ++latestDecodeIdRef.current;

      void (async () => {
        const blob = new Blob([ev.data], { type: "image/jpeg" });
        let bmp: ImageBitmap | undefined;
        try {
          bmp = await createImageBitmap(blob);
        } catch {
          return;
        }

        // A newer WebSocket frame arrived while we were decoding — drop this stale bitmap.
        if (id !== latestDecodeIdRef.current) {
          bmp.close();
          return;
        }

        if (canvas.width !== bmp.width || canvas.height !== bmp.height) {
          canvas.width = bmp.width;
          canvas.height = bmp.height;
          bitmapCtxRef.current = canvas.getContext("bitmaprenderer") as ImageBitmapRenderingContext | null;
        } else if (!bitmapCtxRef.current) {
          bitmapCtxRef.current = canvas.getContext("bitmaprenderer") as ImageBitmapRenderingContext | null;
        }

        fpsStampsRef.current.push(performance.now());

        if (bitmapCtxRef.current) {
          bitmapCtxRef.current.transferFromImageBitmap(bmp);
        } else {
          const ctx2d = canvas.getContext("2d");
          if (ctx2d) {
            ctx2d.drawImage(bmp, 0, 0);
            bmp.close();
          }
        }
      })();
    };

    return () => {
      ws.close();
      bitmapCtxRef.current = null;
      if (fpsInterval) window.clearInterval(fpsInterval);
    };
  }, [attached, fpsLabelRef, updateFpsLabel]);

  const aspect =
    platformInfo?.screenWidth && platformInfo?.screenHeight
      ? platformInfo.screenWidth / platformInfo.screenHeight
      : 9 / 19.5;

  return { canvasRef, aspect };
}
