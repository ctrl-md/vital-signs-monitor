-- Day 2: core tables for Vitalwatch.
-- All patient data in this project is fake. Never put real patient data here.

CREATE TABLE staff (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    full_name     TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'nurse'
                  CHECK (role IN ('nurse', 'doctor', 'admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Emails are not case sensitive: Ada@x.com and ada@x.com are the same person.
CREATE UNIQUE INDEX staff_email_lower_idx ON staff (lower(email));

CREATE TABLE patients (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- A fake hospital number, like VW-0001. Unique so two beds never mix up.
    identifier  TEXT NOT NULL UNIQUE,
    full_name   TEXT NOT NULL,
    date_of_birth DATE,
    sex         TEXT CHECK (sex IN ('female', 'male', 'other')),
    ward        TEXT NOT NULL DEFAULT '',
    bed         TEXT NOT NULL DEFAULT '',
    admitted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- false = discharged. We keep the row and its readings.
    active      BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX patients_active_idx ON patients (active, ward);

-- A wearable (or the simulator). It sends readings with a secret token.
-- We keep only a SHA-256 hash of the token, never the token itself.
CREATE TABLE devices (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    -- Which patient wears it now. NULL = in the store room.
    patient_id   UUID REFERENCES patients (id) ON DELETE SET NULL,
    last_seen_at TIMESTAMPTZ,
    active       BOOLEAN NOT NULL DEFAULT true,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX devices_patient_idx ON devices (patient_id);

-- One reading = one moment. Every vital can be missing (the sensor may not
-- measure it), but a reading must have at least one.
CREATE TABLE readings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    patient_id    UUID NOT NULL REFERENCES patients (id) ON DELETE CASCADE,
    device_id     UUID REFERENCES devices (id) ON DELETE SET NULL,
    source        TEXT NOT NULL DEFAULT 'device' CHECK (source IN ('device', 'manual')),
    heart_rate    SMALLINT CHECK (heart_rate BETWEEN 20 AND 250),
    spo2          SMALLINT CHECK (spo2 BETWEEN 50 AND 100),
    temperature_c NUMERIC(4,1) CHECK (temperature_c BETWEEN 25 AND 45),
    resp_rate     SMALLINT CHECK (resp_rate BETWEEN 3 AND 60),
    systolic_bp   SMALLINT CHECK (systolic_bp BETWEEN 40 AND 300),
    diastolic_bp  SMALLINT CHECK (diastolic_bp BETWEEN 20 AND 200),
    -- recorded_at = when the device measured it. received_at = when we got it.
    recorded_at   TIMESTAMPTZ NOT NULL,
    received_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(heart_rate, spo2, temperature_c, resp_rate, systolic_bp, diastolic_bp) >= 1),
    CHECK (diastolic_bp IS NULL OR systolic_bp IS NULL OR diastolic_bp < systolic_bp)
);

-- The question we ask all day: latest readings for one patient.
CREATE INDEX readings_patient_recorded_idx ON readings (patient_id, recorded_at DESC);

-- Used from Day 5. One early warning score per reading.
-- level: low, low_medium, medium, high (NEWS2 bands).
CREATE TABLE early_warning_scores (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reading_id UUID NOT NULL UNIQUE REFERENCES readings (id) ON DELETE CASCADE,
    score      SMALLINT NOT NULL CHECK (score >= 0),
    parts      JSONB NOT NULL DEFAULT '{}'::jsonb,
    level      TEXT NOT NULL CHECK (level IN ('low', 'low_medium', 'medium', 'high')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Used from Day 6. An alert is something a nurse must look at.
CREATE TABLE alerts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    patient_id      UUID NOT NULL REFERENCES patients (id) ON DELETE CASCADE,
    reading_id      UUID REFERENCES readings (id) ON DELETE SET NULL,
    level           TEXT NOT NULL CHECK (level IN ('low_medium', 'medium', 'high')),
    message         TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'open'
                    CHECK (status IN ('open', 'acknowledged', 'resolved')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    acknowledged_by UUID REFERENCES staff (id) ON DELETE SET NULL,
    acknowledged_at TIMESTAMPTZ
);

CREATE INDEX alerts_status_idx ON alerts (status, created_at DESC);
CREATE INDEX alerts_patient_idx ON alerts (patient_id, created_at DESC);
