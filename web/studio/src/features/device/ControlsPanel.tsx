import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ChevronDown,
  ChevronUp,
  Keyboard,
  Play,
  Square,
  Trash2,
  Home,
  CornerDownLeft,
  Send,
} from "lucide-react";
import { deviceAction } from "@/features/device/api";
import type { PlatformInfo } from "@/shared/types";

interface Props {
  attached: boolean;
  platformInfo: PlatformInfo | null;
  appId: string;
  onAppIdChange: (appId: string) => void;
}

export function ControlsPanel({ attached, platformInfo, appId, onAppIdChange }: Props) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [collapsed, setCollapsed] = useState(false);
  const appIdTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const platform = platformInfo?.platform ?? "ios";
  const isAndroid = platform === "android";

  const run = async (action: string, extra: Record<string, unknown> = {}) => {
    if (!attached) return;
    setBusy(true);
    setError("");
    try {
      await deviceAction({ action, appId, ...extra });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Action failed");
    } finally {
      setBusy(false);
    }
  };

  const saveAppId = useCallback(
    (v: string) => {
      if (appIdTimer.current) clearTimeout(appIdTimer.current);
      appIdTimer.current = setTimeout(() => {
        onAppIdChange(v);
        localStorage.setItem(`choreo-appId-${platform}`, v);
      }, 500);
    },
    [platform, onAppIdChange],
  );

  useEffect(() => {
    return () => {
      if (appIdTimer.current) clearTimeout(appIdTimer.current);
    };
  }, []);

  return (
    <div className="space-y-2">
      <button
        className="flex w-full items-center justify-between text-left"
        onClick={() => setCollapsed((v) => !v)}
      >
        <span className="section-label">Controls</span>
        {collapsed ? (
          <ChevronDown size={13} className="text-ink-muted" />
        ) : (
          <ChevronUp size={13} className="text-ink-muted" />
        )}
      </button>

      {!collapsed && (
        <div className="space-y-3">
          <div className="flex gap-1.5">
            <input
              className="input flex-1 py-1 text-xs"
              value={appId}
              onChange={(e) => saveAppId(e.target.value)}
              placeholder="bundle.id"
              disabled={!attached}
            />
            <button
              className="btn-icon"
              data-tooltip="Launch"
              disabled={!attached || busy || !appId}
              onClick={() => run("launch")}
            >
              {busy ? (
                <span className="block h-3 w-3 animate-spin rounded-full border border-success-text/50 border-t-success-text" />
              ) : (
                <Play size={12} className="text-success-text" />
              )}
            </button>
            <button
              className="btn-icon"
              data-tooltip="Stop"
              disabled={!attached || busy || !appId}
              onClick={() => run("stop")}
            >
              <Square size={12} className="text-ink-muted" />
            </button>
            <button
              className="btn-icon"
              data-tooltip="Wipe"
              disabled={!attached || busy || !appId}
              onClick={() => run("wipe")}
            >
              <Trash2 size={12} className="text-danger-text/80" />
            </button>
          </div>

          <div className="flex items-center justify-center gap-2">
            <button
              className="btn-icon h-8 w-8"
              data-tooltip="Home"
              disabled={!attached || busy}
              onClick={() => run("home")}
            >
              <Home size={14} />
            </button>
            <button
              className="btn-icon h-8 w-8"
              data-tooltip={isAndroid ? "Back" : "Back (Android only)"}
              disabled={!attached || busy || !isAndroid}
              onClick={() => run("back")}
            >
              <CornerDownLeft size={14} />
            </button>
            <button
              className="btn-icon h-8 w-8"
              data-tooltip="Hide keyboard"
              disabled={!attached || busy}
              onClick={() => run("hideKeyboard")}
            >
              <Keyboard size={14} />
            </button>
          </div>

          <div className="flex flex-col items-center gap-1">
            <button
              className="btn-icon"
              disabled={!attached || busy}
              onClick={() => run("swipe", { direction: "UP" })}
            >
              <ArrowUp size={14} />
            </button>
            <div className="flex gap-4">
              <button
                className="btn-icon"
                disabled={!attached || busy}
                onClick={() => run("swipe", { direction: "LEFT" })}
              >
                <ArrowLeft size={14} />
              </button>
              <button
                className="btn-icon"
                disabled={!attached || busy}
                onClick={() => run("swipe", { direction: "DOWN" })}
              >
                <ArrowDown size={14} />
              </button>
              <button
                className="btn-icon"
                disabled={!attached || busy}
                onClick={() => run("swipe", { direction: "RIGHT" })}
              >
                <ArrowRight size={14} />
              </button>
            </div>
          </div>

          <div className="flex gap-1.5">
            <input
              className="input flex-1 py-1 text-xs"
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder="Type text…"
              disabled={!attached}
              onKeyDown={(e) => e.key === "Enter" && text && run("type", { text })}
            />
            <button
              className="btn-icon"
              data-tooltip="Send"
              disabled={!attached || busy || !text}
              onClick={() => run("type", { text })}
            >
              <Send size={12} className="text-accent" />
            </button>
          </div>

          {error && <p className="text-[11px] text-danger-text">{error}</p>}
        </div>
      )}
    </div>
  );
}
