// Live updates from the Go API (Server-Sent Events).
//
// We do not use the browser's EventSource, because it cannot send an
// Authorization header and we will not put the login token in the URL
// (URLs end up in logs). So we read the stream with fetch.

import { API_URL } from "./api.ts";
import type { LiveEvent, LiveKind } from "./types.ts";

const KINDS: readonly LiveKind[] = ["reading", "alert", "alert_updated", "patient"];

/**
 * Turns pieces of an SSE stream into events. Pieces can end in the middle of a
 * line, so we keep the unfinished part until the next piece.
 */
export function createSSEParser(onEvent: (name: string, data: string) => void) {
  let buffer = "";
  let name = "";
  let data: string[] = [];

  function flush() {
    if (data.length > 0) onEvent(name || "message", data.join("\n"));
    name = "";
    data = [];
  }

  return {
    push(chunk: string) {
      buffer += chunk;
      let nl: number;
      while ((nl = buffer.search(/\r\n|\n|\r/)) !== -1) {
        const line = buffer.slice(0, nl);
        const sep = buffer.startsWith("\r\n", nl) ? 2 : 1;
        // A lone \r at the very end could be half of \r\n. Wait for more.
        if (buffer[nl] === "\r" && nl + 1 === buffer.length) return;
        buffer = buffer.slice(nl + sep);

        if (line === "") flush();
        else if (line.startsWith(":")) continue; // comment, used as a heartbeat
        else if (line.startsWith("event:")) name = line.slice(6).trim();
        else if (line.startsWith("data:")) data.push(line.slice(5).replace(/^ /, ""));
      }
    },
  };
}

/** Reads one JSON event. Returns null for anything we do not understand. */
export function toLiveEvent(name: string, data: string): LiveEvent | null {
  if (!(KINDS as readonly string[]).includes(name)) return null;
  try {
    const v = JSON.parse(data) as Partial<LiveEvent>;
    if (typeof v.patient_id !== "string") return null;
    return {
      kind: name as LiveKind,
      patient_id: v.patient_id,
      alert_id: typeof v.alert_id === "string" ? v.alert_id : undefined,
      at: typeof v.at === "string" ? v.at : "",
    };
  } catch {
    return null;
  }
}

export type LiveStatus = "connecting" | "live" | "reconnecting";

export interface StreamOptions {
  token: string;
  signal: AbortSignal;
  onEvent: (e: LiveEvent) => void;
  onStatus: (s: LiveStatus) => void;
  /** Called on 401. The login is no good any more, so we stop. */
  onUnauthorized?: () => void;
  /** For tests. Defaults to the API address. */
  baseUrl?: string;
  /** For tests. */
  retryDelayMs?: (attempt: number) => number;
}

const defaultDelay = (attempt: number) => Math.min(1000 * 2 ** attempt, 15000);

/** Keeps one stream open until the signal aborts. Reconnects with a growing wait. */
export async function runEventStream(opts: StreamOptions): Promise<void> {
  const delay = opts.retryDelayMs ?? defaultDelay;
  let attempt = 0;

  while (!opts.signal.aborted) {
    opts.onStatus(attempt === 0 ? "connecting" : "reconnecting");
    try {
      const res = await fetch(`${opts.baseUrl ?? API_URL}/events`, {
        headers: { Authorization: `Bearer ${opts.token}`, Accept: "text/event-stream" },
        signal: opts.signal,
      });
      if (res.status === 401) {
        opts.onUnauthorized?.();
        return;
      }
      if (!res.ok || !res.body) throw new Error(`events: status ${res.status}`);

      opts.onStatus("live");
      attempt = 0;
      const parser = createSSEParser((name, data) => {
        const ev = toLiveEvent(name, data);
        if (ev) opts.onEvent(ev);
      });
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        parser.push(decoder.decode(value, { stream: true }));
      }
    } catch {
      if (opts.signal.aborted) return;
    }
    if (opts.signal.aborted) return;

    opts.onStatus("reconnecting");
    await new Promise<void>((resolve) => {
      const t = setTimeout(resolve, delay(attempt++));
      opts.signal.addEventListener("abort", () => { clearTimeout(t); resolve(); }, { once: true });
    });
  }
}
