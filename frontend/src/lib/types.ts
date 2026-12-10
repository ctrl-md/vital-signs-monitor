// The shapes the Go API sends. Kept in one file so a change in the API
// shows up as a type error here first.

export interface Staff {
  id: string;
  email: string;
  full_name: string;
  role: "nurse" | "doctor" | "admin";
}

export interface AuthResponse {
  token: string;
  expires_at: string;
  staff: Staff;
}

export type Level = "low" | "low_medium" | "medium" | "high";

/** The five vitals that NEWS2 scores. */
export type ScoredKey = "resp_rate" | "spo2" | "systolic_bp" | "heart_rate" | "temperature_c";
/** Every vital we show. Diastolic is shown but not scored. */
export type VitalKey = ScoredKey | "diastolic_bp";

export interface Patient {
  id: string;
  identifier: string;
  full_name: string;
  date_of_birth: string | null;
  sex: "female" | "male" | "other" | null;
  ward: string;
  bed: string;
  admitted_at: string;
  active: boolean;
}

export interface VitalView {
  value: number;
  recorded_at: string;
  age_seconds: number;
}

export interface ScorePart {
  value: number;
  points: number;
}

export interface ScoreView {
  score: number;
  level: Level;
  parts: Partial<Record<ScoredKey, ScorePart>>;
  missing: ScoredKey[];
  critical: string[];
}

export type AlertStatus = "open" | "acknowledged" | "resolved";

export interface AlertItem {
  id: string;
  patient_id: string;
  level: Exclude<Level, "low">;
  score: number | null;
  message: string;
  status: AlertStatus;
  created_at: string;
  acknowledged_by: string | null;
  acknowledged_at: string | null;
}

export interface DeviceView {
  id: string;
  name: string;
  last_seen_at: string | null;
  online: boolean;
}

export interface WardRow {
  patient: Patient;
  /** Only vitals that are fresh enough to count. A missing key means "not measured lately". */
  vitals: Partial<Record<VitalKey, VitalView>>;
  has_data: boolean;
  score: ScoreView;
  alert: AlertItem | null;
  device: DeviceView | null;
}

export interface WardOverview {
  generated_at: string;
  patients: WardRow[];
}

export type LiveKind = "reading" | "alert" | "alert_updated" | "patient";

export interface LiveEvent {
  kind: LiveKind;
  patient_id: string;
  alert_id?: string;
  at: string;
}
