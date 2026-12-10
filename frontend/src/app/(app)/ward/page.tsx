"use client";

import { PatientCard } from "@/components/patient-card";
import { useLive } from "@/components/live-provider";
import { Alert, Spinner } from "@/components/ui";
import { summarise } from "@/lib/format";

export default function WardPage() {
  const { overview, error } = useLive();

  if (!overview) {
    return error ? <Alert>{error}</Alert> : <Spinner label="Loading the ward..." />;
  }

  const s = summarise(overview.patients);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">Ward</h1>
          <p className="text-sm text-slate-500">Patients who need a nurse most are first.</p>
        </div>
        <dl className="flex gap-4 text-sm">
          <Stat label="Patients" value={s.patients} />
          <Stat label="Open alerts" value={s.openAlerts} danger={s.highAlerts > 0} />
          <Stat label="No data" value={s.noData} warn={s.noData > 0} />
        </dl>
      </div>

      {error ? <Alert>{error} The numbers below may be old.</Alert> : null}

      {overview.patients.length === 0 ? (
        <p className="rounded-xl border border-dashed border-slate-300 bg-white p-8 text-center text-sm text-slate-500">
          No patients on the ward yet. Add a patient and a device with the API (see docs/api.md).
        </p>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {overview.patients.map((row) => (
            <PatientCard key={row.patient.id} row={row} />
          ))}
        </div>
      )}
    </div>
  );
}

function Stat({ label, value, danger, warn }: { label: string; value: number; danger?: boolean; warn?: boolean }) {
  const tone = danger ? "text-red-700" : warn ? "text-amber-700" : "text-slate-900";
  return (
    <div className="text-right">
      <dt className="text-xs text-slate-500">{label}</dt>
      <dd className={`text-lg font-semibold tabular-nums ${tone}`}>{value}</dd>
    </div>
  );
}
