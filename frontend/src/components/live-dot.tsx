"use client";

import { useLive } from "@/components/live-provider";

const TEXT = { live: "Live", connecting: "Connecting...", reconnecting: "Reconnecting..." } as const;

export function LiveDot() {
  const { status, error } = useLive();
  // The stream can be up while the data load fails, and the other way round. Either is a problem.
  const ok = status === "live" && !error;
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-slate-500" aria-live="polite">
      <span className={`h-2 w-2 rounded-full ${ok ? "bg-emerald-500" : "bg-amber-500"}`} />
      {error ? "Data not updating" : TEXT[status]}
    </span>
  );
}
