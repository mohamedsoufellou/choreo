import { AlertCircle, AlertTriangle, X } from "lucide-react";
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";

export type UxToastSeverity = "blocker" | "major";

export interface UxToast {
  id: string;
  severity: UxToastSeverity;
  title: string;
  description: string;
  screen?: string;
}

interface UxNotificationsContextValue {
  pushToast: (toast: Omit<UxToast, "id">) => void;
}

const UxNotificationsContext = createContext<UxNotificationsContextValue | null>(null);

const AUTO_DISMISS_MS = 7000;

function toastTone(severity: UxToastSeverity) {
  if (severity === "blocker") {
    return {
      Icon: AlertCircle,
      wrap: "border-danger/40 bg-danger-muted/95 text-danger-text shadow-lg shadow-danger/10",
      badge: "Critical",
    };
  }
  return {
    Icon: AlertTriangle,
    wrap: "border-warning/40 bg-warning-muted/95 text-warning-text shadow-lg shadow-warning/10",
    badge: "Problem",
  };
}

function ToastCard({ toast, onDismiss }: { toast: UxToast; onDismiss: (id: string) => void }) {
  const { Icon, wrap, badge } = toastTone(toast.severity);

  useEffect(() => {
    const id = window.setTimeout(() => onDismiss(toast.id), AUTO_DISMISS_MS);
    return () => window.clearTimeout(id);
  }, [toast.id, onDismiss]);

  return (
    <div
      role="alert"
      className={`pointer-events-auto flex w-[min(360px,calc(100vw-2rem))] items-start gap-2.5 rounded-xl border px-3 py-2.5 backdrop-blur-sm ${wrap}`}
    >
      <Icon size={16} className="mt-0.5 shrink-0 opacity-90" />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5">
          <span className="text-[10px] font-semibold uppercase tracking-wide opacity-90">{badge}</span>
          {toast.screen && <span className="truncate text-[10px] opacity-70">· {toast.screen}</span>}
        </div>
        <p className="mt-0.5 text-[12px] font-medium leading-snug text-ink">{toast.title}</p>
        <p className="mt-0.5 text-[11px] leading-snug opacity-90 line-clamp-3">{toast.description}</p>
      </div>
      <button
        type="button"
        className="shrink-0 rounded-md p-1 opacity-70 hover:opacity-100"
        aria-label="Dismiss"
        onClick={() => onDismiss(toast.id)}
      >
        <X size={14} />
      </button>
    </div>
  );
}

export function UxNotificationsProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<UxToast[]>([]);
  const seqRef = useRef(0);

  const dismiss = useCallback((id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const pushToast = useCallback((toast: Omit<UxToast, "id">) => {
    seqRef.current += 1;
    const id = `ux-toast-${seqRef.current}`;
    setToasts((prev) => [...prev.slice(-4), { ...toast, id }]);
  }, []);

  return (
    <UxNotificationsContext.Provider value={{ pushToast }}>
      {children}
      <div
        aria-live="polite"
        className="pointer-events-none fixed bottom-4 right-4 z-[9999] flex flex-col gap-2"
      >
        {toasts.map((t) => (
          <ToastCard key={t.id} toast={t} onDismiss={dismiss} />
        ))}
      </div>
    </UxNotificationsContext.Provider>
  );
}

export function useUxNotifications() {
  const ctx = useContext(UxNotificationsContext);
  if (!ctx) {
    throw new Error("useUxNotifications must be used within UxNotificationsProvider");
  }
  return ctx;
}
