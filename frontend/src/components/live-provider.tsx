"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";

import { useAuthed } from "@/components/auth-provider";
import { api } from "@/lib/api";
import { messageOf } from "@/lib/errors";
import { runEventStream, type LiveStatus } from "@/lib/sse";
import type { WardOverview } from "@/lib/types";

interface LiveValue {
  /** Is the live connection up. */
  status: LiveStatus;
  /** The newest ward picture, or null before the first load. */
  overview: WardOverview | null;
  /** Set when the last load failed. The old picture stays on screen, marked stale. */
  error: string | null;
  /** Ask for a fresh picture now (after a nurse acknowledges an alert, for example). */
  refresh: () => void;
}

const LiveContext = createContext<LiveValue | null>(null);

export function useLive(): LiveValue {
  const v = useContext(LiveContext);
  if (!v) throw new Error("useLive must be used inside LiveProvider");
  return v;
}

// After an event we wait a moment and then load once, so a device that sends
// every second does not make a request every second per open screen.
const EVENT_DELAY_MS = 600;
// A backup load, so the screen is right even if an event is missed. It also
// moves the "5 s ago" labels on.
const POLL_MS = 10_000;

/** Keeps one live connection and one ward picture for all staff pages. Must be inside AuthGate. */
export function LiveProvider({ children }: { children: ReactNode }) {
  const { token, logout } = useAuthed();
  const [status, setStatus] = useState<LiveStatus>("connecting");
  const [overview, setOverview] = useState<WardOverview | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Answers can arrive out of order. Only the newest request may update the screen.
  const latest = useRef(0);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      const id = ++latest.current;
      try {
        const ov = await api.wardOverview(token, signal);
        if (id !== latest.current) return;
        setOverview(ov);
        setError(null);
      } catch (err) {
        if (signal?.aborted || id !== latest.current) return;
        setError(messageOf(err));
      }
    },
    [token],
  );

  const refresh = useCallback(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const controller = new AbortController();
    // Start on the next tick, not inside the effect body.
    const first = setTimeout(() => void load(controller.signal), 0);

    const poll = setInterval(() => void load(controller.signal), POLL_MS);

    void runEventStream({
      token,
      signal: controller.signal,
      onStatus: setStatus,
      onUnauthorized: logout,
      onEvent: () => {
        if (timer.current) return; // one load is already waiting
        timer.current = setTimeout(() => {
          timer.current = null;
          void load(controller.signal);
        }, EVENT_DELAY_MS);
      },
    });

    return () => {
      controller.abort();
      clearTimeout(first);
      clearInterval(poll);
      if (timer.current) clearTimeout(timer.current);
      timer.current = null;
    };
  }, [token, logout, load]);

  const value = useMemo(() => ({ status, overview, error, refresh }), [status, overview, error, refresh]);
  return <LiveContext.Provider value={value}>{children}</LiveContext.Provider>;
}
