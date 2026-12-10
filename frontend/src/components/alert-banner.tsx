"use client";

import { useEffect } from "react";

import { useLive } from "@/components/live-provider";
import { urgentRows } from "@/lib/format";

/** Red bar at the top of every staff page while a high alert is waiting for a nurse. */
export function AlertBanner() {
  const { overview } = useLive();
  const urgent = overview ? urgentRows(overview.patients) : [];

  // Show the count in the browser tab, so it is seen from another tab.
  useEffect(() => {
    const base = "Vitalwatch";
    document.title = urgent.length > 0 ? `(${urgent.length}) ALERT - ${base}` : base;
    return () => {
      document.title = base;
    };
  }, [urgent.length]);

  if (urgent.length === 0) return null;

  return (
    <div role="alert" aria-live="assertive" className="border-b border-red-700 bg-red-600 text-white">
      <ul className="mx-auto w-full max-w-6xl space-y-1 px-4 py-2 text-sm">
        {urgent.map((r) => (
          <li key={r.patient.id} className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold">
              High alert: {r.patient.full_name}
              {r.patient.bed ? ` (bed ${r.patient.bed})` : ""} needs a nurse now.
            </span>
            <a
              href={`#patient-${r.patient.id}`}
              className="rounded bg-white px-3 py-1 text-xs font-semibold text-red-700 hover:bg-red-50"
            >
              Go to patient
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}
