// Small pure helpers for the screens. No React in here, so they are easy to test.

import type { Level, ScoredKey, VitalKey, WardRow } from "./types";

export const LEVELS: Record<Level, { label: string; badge: string; card: string }> = {
  low: {
    label: "Low",
    badge: "bg-emerald-100 text-emerald-800 ring-emerald-600/20",
    card: "border-slate-200",
  },
  low_medium: {
    label: "Low-medium",
    badge: "bg-yellow-100 text-yellow-900 ring-yellow-600/30",
    card: "border-yellow-400",
  },
  medium: {
    label: "Medium",
    badge: "bg-orange-100 text-orange-900 ring-orange-600/30",
    card: "border-orange-400",
  },
  high: {
    label: "High",
    badge: "bg-red-600 text-white ring-red-700/40",
    card: "border-red-500",
  },
};

export const VITALS: { key: VitalKey; label: string; unit: string }[] = [
  { key: "heart_rate", label: "Heart rate", unit: "bpm" },
  { key: "spo2", label: "SpO2", unit: "%" },
  { key: "resp_rate", label: "Breathing", unit: "/min" },
  { key: "systolic_bp", label: "Blood pressure", unit: "mmHg" },
  { key: "temperature_c", label: "Temperature", unit: "°C" },
];

export const PART_NAMES: Record<ScoredKey, string> = {
  resp_rate: "breathing rate",
  spo2: "oxygen saturation",
  systolic_bp: "blood pressure",
  heart_rate: "heart rate",
  temperature_c: "temperature",
};

/** "12 s ago", "5 min ago", "2 h ago". */
export function formatAge(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "";
  if (seconds < 5) return "just now";
  if (seconds < 60) return `${Math.round(seconds)} s ago`;
  const min = Math.floor(seconds / 60);
  if (min < 60) return `${min} min ago`;
  const h = Math.floor(min / 60);
  const rest = min % 60;
  return rest === 0 || h >= 6 ? `${h} h ago` : `${h} h ${rest} min ago`;
}

/** Temperature has one decimal. The rest are whole numbers. */
export function formatValue(key: VitalKey, value: number): string {
  return key === "temperature_c" ? value.toFixed(1) : String(Math.round(value));
}

/** Blood pressure reads as 120/80. If only the top number is there, show it with a dash. */
export function formatBP(systolic: number | undefined, diastolic: number | undefined): string {
  if (systolic === undefined) return "—";
  return diastolic === undefined ? `${Math.round(systolic)}/—` : `${Math.round(systolic)}/${Math.round(diastolic)}`;
}

/** A wrist-sensor value older than this is shown greyed out, so nobody reads old numbers as live. */
export const STALE_SECONDS = 120;

/**
 * Heart rate, SpO2 and breathing come from the wristband and should be seconds
 * old, so after two minutes they are greyed out. Blood pressure and temperature
 * are taken by hand every few hours. Their age is shown but they are not greyed,
 * because an hour-old blood pressure is normal and still counts in the score.
 * (The server drops them after 6 hours.)
 */
export function isStale(key: VitalKey, ageSeconds: number): boolean {
  if (key === "systolic_bp" || key === "diastolic_bp" || key === "temperature_c") return false;
  return ageSeconds > STALE_SECONDS;
}

export interface WardSummary {
  patients: number;
  openAlerts: number;
  highAlerts: number;
  noData: number;
}

export function summarise(rows: WardRow[]): WardSummary {
  let openAlerts = 0;
  let highAlerts = 0;
  let noData = 0;
  for (const r of rows) {
    if (r.alert?.status === "open") {
      openAlerts++;
      if (r.alert.level === "high") highAlerts++;
    }
    if (!r.has_data) noData++;
  }
  return { patients: rows.length, openAlerts, highAlerts, noData };
}

/** Rows whose alert is open and high: a nurse is needed now. */
export function urgentRows(rows: WardRow[]): WardRow[] {
  return rows.filter((r) => r.alert?.status === "open" && r.alert.level === "high");
}

export function bed(row: WardRow): string {
  const { ward, bed } = row.patient;
  if (ward && bed) return `${ward}, bed ${bed}`;
  return ward || (bed ? `Bed ${bed}` : "No bed set");
}
