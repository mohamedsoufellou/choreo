import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";

const STORAGE_KEY = "choreo-studio-split-ratio";
const DEFAULT_RATIO = 0.4;
const MIN_RATIO = 0.2;
const MAX_RATIO = 0.8;

interface Props {
  top: ReactNode;
  bottom: ReactNode;
}

function loadRatio(): number {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) {
      const n = parseFloat(raw);
      if (!Number.isNaN(n) && n >= MIN_RATIO && n <= MAX_RATIO) return n;
    }
  } catch {
    // ignore
  }
  return DEFAULT_RATIO;
}

export function SplitPane({ top, bottom }: Props) {
  const [ratio, setRatio] = useState(loadRatio);
  const [dragging, setDragging] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  const onMouseMove = useCallback((e: MouseEvent) => {
    const el = containerRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const next = (e.clientY - rect.top) / rect.height;
    const clamped = Math.min(MAX_RATIO, Math.max(MIN_RATIO, next));
    setRatio(clamped);
  }, []);

  const onMouseUp = useCallback(() => {
    setDragging(false);
  }, []);

  useEffect(() => {
    if (!dragging) return;
    window.addEventListener("mousemove", onMouseMove);
    window.addEventListener("mouseup", onMouseUp);
    return () => {
      window.removeEventListener("mousemove", onMouseMove);
      window.removeEventListener("mouseup", onMouseUp);
    };
  }, [dragging, onMouseMove, onMouseUp]);

  useEffect(() => {
    try {
      localStorage.setItem(STORAGE_KEY, String(ratio));
    } catch {
      // ignore
    }
  }, [ratio]);

  const topPct = `${ratio * 100}%`;
  const bottomPct = `${(1 - ratio) * 100}%`;

  return (
    <div ref={containerRef} className="flex h-full min-h-0 flex-col">
      <div className="min-h-0 overflow-hidden" style={{ flex: `0 0 ${topPct}` }}>
        {top}
      </div>
      <div
        className={`relative z-10 h-1 shrink-0 cursor-row-resize bg-surface-border transition-colors hover:bg-accent/40 ${
          dragging ? "bg-accent/60" : ""
        }`}
        onMouseDown={() => setDragging(true)}
        title="Drag to resize"
      />
      <div className="min-h-0 overflow-hidden" style={{ flex: `0 0 ${bottomPct}` }}>
        {bottom}
      </div>
    </div>
  );
}
