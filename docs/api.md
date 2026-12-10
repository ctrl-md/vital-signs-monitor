# API (Days 1 to 8)

All bodies are JSON. Errors look like `{"error": "message"}`.

Two kinds of login:

- **Staff:** `Authorization: Bearer <jwt>` from `/auth/login`. Used for everything except `POST /readings`.
- **Device:** `Authorization: Bearer vw_...` from `POST /devices`. Used only for `POST /readings`.

## Health

`GET /health` returns 200 `{"status":"ok","database":"up"}` or 503 when the database is down.

## Staff accounts

| Route | Body | Reply |
|-------|------|-------|
| `POST /auth/register` | `email`, `password` (8 to 72 chars), `full_name` | 201 token + staff. Role is always `nurse`. Turn off with `ALLOW_REGISTRATION=false`. |
| `POST /auth/login` | `email`, `password` | 200 token + staff |
| `GET /auth/me` | | 200 staff |

To make someone a doctor or admin, change `role` in the database.

## Patients (staff)

| Route | Notes |
|-------|-------|
| `POST /patients` | `identifier` (2 to 32 letters, numbers, `-`, `_`), `full_name`, optional `date_of_birth` (YYYY-MM-DD), `sex` (female, male, other), `ward`, `bed`. 409 if the identifier exists. |
| `GET /patients?status=active\|discharged\|all` | Default is `active`. |
| `GET /patients/{id}` | 404 for an unknown or badly formed id. |
| `PATCH /patients/{id}` | Any of `full_name`, `ward`, `bed`, `active`. `{"active": false}` discharges. |

## Devices (staff)

| Route | Notes |
|-------|-------|
| `POST /devices` | `name`, optional `patient_id`. The reply has `token`. **It is shown once.** |
| `GET /devices`, `GET /devices/{id}` | Never show the token. `last_seen_at` shows when it last called. |
| `PATCH /devices/{id}` | `name`, `active`. `{"active": false}` switches the token off. |
| `PUT /devices/{id}/patient` | `{"patient_id": "<id>"}` to assign, `{"patient_id": null}` to take it off. The key must be present. |

Lost a token? Register a new device and switch the old one off.

## Readings

`POST /readings` (device token). Send any of these. At least one is needed:

```json
{
  "heart_rate": 78, "spo2": 97, "temperature_c": 36.8, "resp_rate": 16,
  "systolic_bp": 120, "diastolic_bp": 80,
  "recorded_at": "2026-01-31T08:00:00Z"
}
```

- `recorded_at` is optional. Empty means now. It cannot be more than 5 minutes ahead or more than 7 days old (a device may send a saved backlog).
- Blood pressure is sent as a pair.
- The patient is the one the device is assigned to. A `patient_id` in the body is ignored.

| Status | Why |
|-------:|-----|
| 201 | saved |
| 401 | no token, wrong token, or the device is switched off |
| 409 | the device has no patient, or the patient was discharged |
| 422 | a value is out of range or the combination is wrong |

Staff routes:

| Route | Notes |
|-------|-------|
| `POST /patients/{id}/readings` | A nurse types in a reading. Same body. `source` becomes `manual`. |
| `GET /patients/{id}/readings?limit=100&since=<RFC3339>` | Newest first. `limit` 1 to 1000. |
| `GET /readings/latest` | The newest reading of every active patient. A reading may hold only some vitals, so the dashboard fills the gaps from older readings. Use `GET /ward/overview` for that. |

### What happens after a reading is saved

Every saved reading goes through the same steps, in this order:

1. The server builds a snapshot of the patient's latest vitals (see [news2.md](news2.md)) and scores it with NEWS2.
2. The score is saved for that reading.
3. If this reading is the **newest** one for the patient, the alert rules run. A backlog reading (older than one already saved) never raises an alert.
4. An event is sent to anyone watching `/events`.

If the score or alert step fails, the reading is still saved and the nurse still gets the live update. The error is only logged.

## Scores (staff)

`GET /patients/{id}/scores?limit=100` returns the saved NEWS2 scores, newest first.

Each has `reading_id`, `score`, `level` (`low`, `low_medium`, `medium`, `high`) and `detail`: the points for each vital (`parts`), what was not measured (`missing`), any safety override (`critical`) and the age of each value in seconds (`ages_seconds`).

## Alerts (staff)

| Route | Notes |
|-------|-------|
| `GET /alerts?status=active\|open\|acknowledged\|resolved\|all&patient_id=&limit=` | Default is `active` (open + acknowledged). 422 for a bad filter. |
| `POST /alerts/{id}/acknowledge` | "I have seen it." Only an `open` alert. 409 otherwise, 404 if unknown. |
| `POST /alerts/{id}/resolve` | "It is dealt with." Only a live alert. 409 if already resolved. |

Alert fields: `id`, `patient_id`, `reading_id`, `level`, `score`, `message` (a plain sentence), `status` (`open`, `acknowledged`, `resolved`), `created_at`, `acknowledged_by/at`, `resolved_by/at`. A resolved alert with `resolved_by: null` was replaced by a worse one.

A patient has **at most one live alert**. The database enforces this. Rules are in [news2.md](news2.md).

Discharging a patient resolves their live alert.

## Ward overview (staff)

`GET /ward/overview` is what the dashboard shows. One row per active patient with:

- `patient`, `vitals` (latest value of each vital with `recorded_at` and `age_seconds`), `has_data`
- `score` (`score`, `level`, `parts`, `missing`, `critical`), worked out **now**. A silent device shows `has_data: false`, not an old calm score.
- `alert` (the live alert or null) and `device` (`online` = seen in the last 2 minutes)

Order: live alert level, open before acknowledged, score level, score, no data, ward and bed.

## Live updates (staff)

`GET /events` is a Server-Sent Events stream. Send the normal `Authorization` header (the browser's `EventSource` cannot, so the app uses `fetch`).

Each event is `event: <kind>` and `data: {"patient_id": "...", "alert_id": "..."}`. Kinds: `reading`, `alert`, `alert_updated`, `patient`. Events carry **no patient data**. The page reloads the overview when one arrives.
