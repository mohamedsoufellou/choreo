import { useEffect, useState } from "react";
import type { StudioEvent } from "@/shared/types";
import { wsURL } from "@/shared/api/client";

export function useEventStream() {
  const [events, setEvents] = useState<StudioEvent[]>([]);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    const ws = new WebSocket(wsURL("/ws/events"));
    ws.onopen = () => setConnected(true);
    ws.onclose = () => setConnected(false);
    ws.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data) as StudioEvent;
        setEvents((prev) => [...prev.slice(-199), parsed]);
      } catch {
        // ignore malformed events
      }
    };
    return () => ws.close();
  }, []);

  return { events, connected, clear: () => setEvents([]) };
}
