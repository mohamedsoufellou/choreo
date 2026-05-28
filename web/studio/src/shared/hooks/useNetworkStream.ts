import { useCallback, useEffect, useState } from "react";
import type { NetworkEntry, NetworkProxyInfo } from "@/shared/types";
import { fetchNetworkSnapshot } from "@/features/network/api";
import { wsURL } from "@/shared/api/client";

export function useNetworkStream() {
  const [entries, setEntries] = useState<NetworkEntry[]>([]);
  const [connected, setConnected] = useState(false);
  const [supported, setSupported] = useState(false);
  const [proxy, setProxy] = useState<NetworkProxyInfo | null>(null);

  const refreshProxy = useCallback(async () => {
    try {
      const snap = await fetchNetworkSnapshot();
      setSupported(snap.supported);
      if (snap.proxy) setProxy(snap.proxy);
      return snap.proxy ?? null;
    } catch {
      return null;
    }
  }, []);

  useEffect(() => {
    let cancelled = false;

    fetchNetworkSnapshot()
      .then((snap) => {
        if (!cancelled) {
          setEntries(snap.entries);
          setSupported(snap.supported);
          if (snap.proxy) setProxy(snap.proxy);
        }
      })
      .catch(() => {});

    const ws = new WebSocket(wsURL("/ws/network"));
    ws.onopen = () => {
      if (!cancelled) setConnected(true);
    };
    ws.onclose = () => {
      if (!cancelled) setConnected(false);
    };
    ws.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data) as {
          type?: string;
          entries?: NetworkEntry[];
          supported?: boolean;
          proxy?: NetworkProxyInfo;
        };
        if (parsed.type === "network_status") {
          setSupported(!!parsed.supported);
          if (parsed.proxy) setProxy(parsed.proxy);
          return;
        }
        if (parsed.type === "network_batch" && parsed.entries?.length) {
          setSupported(true);
          setEntries((prev) => {
            const seen = new Set(prev.map((e) => e.id));
            const next = [...prev];
            for (const entry of parsed.entries!) {
              if (!seen.has(entry.id)) {
                next.push(entry);
                seen.add(entry.id);
              }
            }
            return next.slice(-499);
          });
        }
      } catch {
        // ignore malformed
      }
    };

    return () => {
      cancelled = true;
      ws.close();
    };
  }, []);

  return {
    entries,
    connected,
    supported,
    proxy,
    clear: () => setEntries([]),
    refreshProxy,
  };
}
