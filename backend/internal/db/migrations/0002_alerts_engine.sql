-- Day 6: what the alerts engine needs.

ALTER TABLE alerts
    ADD COLUMN score       SMALLINT,
    ADD COLUMN resolved_at TIMESTAMPTZ,
    -- NULL here with status 'resolved' means a newer alert replaced this one.
    ADD COLUMN resolved_by UUID REFERENCES staff (id) ON DELETE SET NULL;

-- A patient has at most one live alert (open or acknowledged) at a time. This
-- is what stops two readings that arrive together from raising two alerts.
CREATE UNIQUE INDEX alerts_one_active_per_patient_idx
    ON alerts (patient_id) WHERE status IN ('open', 'acknowledged');
