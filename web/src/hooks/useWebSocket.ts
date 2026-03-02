import { useEffect, useRef, useState, useCallback } from 'react';
import type { Event } from '../types/events';

interface UseWebSocketOptions {
  url: string;
  maxEvents?: number;
  reconnectInterval?: number;
}

interface UseWebSocketResult {
  events: Event[];
  connected: boolean;
  error: string | null;
  clearEvents: () => void;
}

export function useWebSocket({
  url,
  maxEvents = 500,
  reconnectInterval = 3000,
}: UseWebSocketOptions): UseWebSocketResult {
  const [events, setEvents] = useState<Event[]>([]);
  const [connected, setConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const reconnectTimeoutRef = useRef<number | null>(null);

  const connect = useCallback(() => {
    if (wsRef.current?.readyState === WebSocket.OPEN) {
      return;
    }

    try {
      const ws = new WebSocket(url);
      wsRef.current = ws;

      ws.onopen = () => {
        setConnected(true);
        setError(null);
        console.log('WebSocket connected');
      };

      ws.onmessage = (event) => {
        try {
          const data: Event = JSON.parse(event.data);
          setEvents((prev) => {
            const updated = [data, ...prev];
            return updated.slice(0, maxEvents);
          });
        } catch (err) {
          console.error('Failed to parse WebSocket message:', err);
        }
      };

      ws.onclose = () => {
        setConnected(false);
        console.log('WebSocket disconnected, reconnecting...');
        reconnectTimeoutRef.current = window.setTimeout(connect, reconnectInterval);
      };

      ws.onerror = (err) => {
        console.error('WebSocket error:', err);
        setError('Connection error');
      };
    } catch (err) {
      setError('Failed to connect');
      reconnectTimeoutRef.current = window.setTimeout(connect, reconnectInterval);
    }
  }, [url, maxEvents, reconnectInterval]);

  useEffect(() => {
    connect();

    return () => {
      if (reconnectTimeoutRef.current) {
        clearTimeout(reconnectTimeoutRef.current);
      }
      if (wsRef.current) {
        wsRef.current.close();
      }
    };
  }, [connect]);

  const clearEvents = useCallback(() => {
    setEvents([]);
  }, []);

  return { events, connected, error, clearEvents };
}
