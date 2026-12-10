# Database schema

Migrations live in `backend/internal/db/migrations/`. The server runs any new file when it starts and records it in `schema_migrations`. Each file runs in one transaction, so a failed migration leaves nothing half done.

| Table | What it holds |
|-------|---------------|
| `staff` | Nurses, doctors, admins. Email is unique ignoring case. Password is a bcrypt hash. |
| `patients` | Fake patients. `identifier` (like VW-0001) is unique. `active=false` means discharged. |
| `devices` | Wearables. `token_hash` is the SHA-256 of the device token. `patient_id` is who wears it now (null = not assigned). |
| `readings` | One row per moment. Every vital can be null, but at least one must be set. |
| `early_warning_scores` | One NEWS2 score per reading (`score`, `level`, and `parts` JSON with the detail). Saved again if the same reading is re-scored. |
| `alerts` | Things a nurse must look at. `status` is `open`, `acknowledged` or `resolved`. |

## readings

| Column | Allowed |
|--------|---------|
| `heart_rate` | 20 to 250 bpm |
| `spo2` | 50 to 100 % |
| `temperature_c` | 25.0 to 45.0 (one decimal) |
| `resp_rate` | 3 to 60 per minute |
| `systolic_bp` / `diastolic_bp` | 40 to 300 / 20 to 200 mmHg, diastolic lower than systolic |
| `source` | `device` or `manual` |
| `recorded_at` | when the device measured it |
| `received_at` | when the server got it |

These are limits for "possible", not "normal". A heart rate of 30 is dangerous but real. 400 is a broken sensor. The Go code checks the same limits first and gives a clear error. The database checks again as a second guard.

Index `readings (patient_id, recorded_at DESC)` makes "latest readings for this patient" fast.

## What happens when something is deleted

- Delete a **device**: its readings stay (`device_id` becomes null).
- Delete a **patient**: their readings, scores and alerts go too.
- Discharging a patient (`active=false`) deletes nothing. It only stops new readings and hides them from the default list.

## alerts (migration 0002)

Added `score`, `resolved_at`, `resolved_by`, and this index:

```sql
CREATE UNIQUE INDEX alerts_one_active_per_patient_idx
  ON alerts (patient_id) WHERE status IN ('open','acknowledged');
```

So a patient can never have two live alerts, even if two readings arrive at the same moment. The loser of that race gets a unique-violation and the code treats it as "already alerted".

Life of an alert: `open` → `acknowledged` → `resolved`. When the patient gets worse, the old alert is resolved with `resolved_by = NULL` and a new, higher one is created, in one transaction.
