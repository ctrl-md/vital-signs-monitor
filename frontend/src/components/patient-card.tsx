"use client";

import { useState } from "react";

import { useAuthed } from "@/components/auth-provider";
import { LevelBadge } from "@/components/level-badge";
import { useLive } from "@/components/live-provider";
import { Button } from "@/components/ui";
import { api } from "@/lib/api";
import { messageOf } from "@/lib/errors";
import {
  LEVELS,
  PART_NAMES,
  VITALS,
  bed,
  formatAge,
  formatBP,
  formatValue,
  isStale,
} from "@/lib/format";
import type { ScoredKey, VitalKey, WardRow } from "@/lib/types";

export function PatientCard({ row }: { row: WardRow }) {
  const { token } = useAuthed();
  const { refresh } = useLive();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const { patient, alert, device, score } = row;
  // A live alert colours the card by its own level. Otherwise by the current score.
  const border = LEVELS[alert ? alert.level : row.has_data ? score.level : "low"].card;

  async function act(kind: "ack" | "resolve") {
    if (!alert) return;
    setBusy(true);
    setError(null);
    try {
      if (kind === "ack") await api.acknowledgeAlert(token, alert.id);
      else await api.resolveAlert(token, alert.id);
      refresh();
    } catch (err) {
      setError(messageOf(err));
      refresh(); // maybe a colleague already handled it
    } finally {
      setBusy(false);
    }
  }

  return (
    <article
      id={`patient-${patient.id}`}
      aria-label={patient.full_name}
      className={`space-y-3 rounded-xl border-2 bg-white p-4 shadow-sm ${border}`}
    >
      <header className="flex items-start justify-between gap-2">
        <div>
          <h2 className="font-semibold text-slate-900">{patient.full_name}</h2>
          <p className="text-xs text-slate-500">
            {bed(row)} · {patient.identifier}
          </p>
        </div>
        {row.has_data ? (
          <LevelBadge level={score.level} score={score.score} />
        ) : (
          <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-semibold text-slate-600 ring-1 ring-inset ring-slate-300">
            No data
          </span>
        )}
      </header>

      {!row.has_data ? (
        <p className="rounded-md bg-slate-50 px-3 py-2 text-sm text-slate-600">
          No recent readings. Check the patient and the device. The score is not known.
        </p>
      ) : (
        <>
          <dl className="grid grid-cols-3 gap-2 text-center">
            {VITALS.map((v) => (
              <VitalTile key={v.key} row={row} vitalKey={v.key} label={v.label} unit={v.unit} />
            ))}
          </dl>
          {score.missing.length > 0 ? (
            <p className="text-xs text-slate-500">
              Not measured lately: {score.missing.map((k) => PART_NAMES[k]).join(", ")}. The score may be lower than it really is.
            </p>
          ) : null}
        </>
      )}

      {score.critical.length > 0 ? (
        <p className="text-sm font-semibold text-red-700">Critical: {score.critical.join("; ")}.</p>
      ) : null}

      {alert ? (
        <div className="space-y-2 rounded-md bg-slate-50 p-3 text-sm">
          <div className="flex items-center justify-between gap-2">
            <LevelBadge level={alert.level} />
            <span className="text-xs font-medium capitalize text-slate-600">{alert.status}</span>
          </div>
          <p className="text-slate-800">{alert.message}</p>
          <div className="flex gap-2">
            {alert.status === "open" ? (
              <Button onClick={() => act("ack")} disabled={busy}>
                Acknowledge
              </Button>
            ) : null}
            <Button variant="ghost" onClick={() => act("resolve")} disabled={busy}>
              Resolve
            </Button>
          </div>
          {error ? (
            <p role="alert" className="text-xs text-red-700">
              {error}
            </p>
          ) : null}
        </div>
      ) : null}

      <footer className="flex items-center gap-1.5 text-xs text-slate-500">
        {device ? (
          <>
            <span className={`h-2 w-2 rounded-full ${device.online ? "bg-emerald-500" : "bg-slate-400"}`} />
            {device.name}: {device.online ? "online" : device.last_seen_at ? "offline" : "never connected"}
          </>
        ) : (
          <>
            <span className="h-2 w-2 rounded-full bg-slate-300" />
            No device assigned
          </>
        )}
      </footer>
    </article>
  );
}

function VitalTile({
  row,
  vitalKey,
  label,
  unit,
}: {
  row: WardRow;
  vitalKey: VitalKey;
  label: string;
  unit: string;
}) {
  const view = row.vitals[vitalKey];
  const isBP = vitalKey === "systolic_bp";
  const points = row.score.parts[vitalKey as ScoredKey]?.points ?? 0;

  const text = isBP
    ? formatBP(view?.value, row.vitals.diastolic_bp?.value)
    : view
      ? formatValue(vitalKey, view.value)
      : "—";
  const stale = view ? isStale(vitalKey, view.age_seconds) : false;

  // Points show as a number, not only as a colour.
  const tone =
    points >= 3 ? "bg-red-50 text-red-800" : points > 0 ? "bg-amber-50 text-amber-900" : "bg-slate-50 text-slate-900";

  return (
    <div className={`rounded-md px-1 py-2 ${tone} ${stale ? "opacity-50" : ""}`}>
      <dt className="text-xs leading-tight text-slate-500">{label}</dt>
      <dd className="text-lg font-semibold leading-tight tabular-nums">{text}</dd>
      <dd className="text-xs text-slate-500">{view ? unit : "not measured"}</dd>
      {view ? (
        <dd className="text-xs text-slate-500">
          {formatAge(view.age_seconds)}
          {points > 0 ? ` · +${points}` : ""}
        </dd>
      ) : null}
    </div>
  );
}
