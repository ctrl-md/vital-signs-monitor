# Vitalwatch

Vitalwatch watches a patient's vital signs and warns the nurse early, before the patient gets worse.

A wearable (or a simulator) sends heart rate, oxygen, temperature, breathing rate and blood pressure to a Go backend. The backend scores every reading with NEWS2, the early warning score used in hospitals, and raises an alert when the score climbs. An AI model explains the trend in plain words, but **it can only raise concern, never lower it**. The rules decide.

> Everything here is a portfolio project. Use fake data only. Vitalwatch is not a medical device and must not be used to care for real patients.

**Status: Day 2 of 15** (plan days 1 to 8 are in: API, NEWS2 scoring, alerts, login page and the live ward dashboard).

## Stack

- **Backend:** Go (standard library `net/http`), Postgres 16, pgx, bcrypt
- **Frontend:** Next.js + TypeScript, Tailwind (login and live ward dashboard)
- **Device:** a Go simulator (Day 10), then an ESP32 (Day 11)
- **AI:** an LLM for trend explanation (Day 12), with the rules in charge

## Run it

You need Go 1.22+, Node 20+ and Docker.

```bash
# 1. Start Postgres
docker compose up -d

# 2. Settings
cp .env.example backend/.env
# open backend/.env and set JWT_SECRET (openssl rand -hex 32)

# 3. Run the API (it makes the tables on first start)
cd backend
go mod tidy
go run ./cmd/server
```

Check it: `curl http://localhost:8080/health` should say `{"status":"ok","database":"up"}`.

Run the tests: `cd backend && go test ./...` (no database needed).

Then the dashboard, in a second terminal:

```bash
cd frontend
cp .env.example .env.local
npm install
npm run dev
```

Open http://localhost:3000, make a nurse account, add a patient and a device (see below), send readings, and watch the ward page update live.
Frontend checks: `npm run lint && npm run typecheck && npm test && npm run build`.

## Try the API

```bash
API=http://localhost:8080

# a nurse account
curl -s $API/auth/register -H 'Content-Type: application/json' \
  -d '{"email":"nurse@example.com","password":"Passw0rd123","full_name":"Nurse One"}'
# copy the "token" from the reply
TOKEN=...

# a fake patient
curl -s $API/patients -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"identifier":"VW-0001","full_name":"Ada Test","ward":"A","bed":"3"}'

# a device, assigned to that patient. The reply shows the device token ONCE.
curl -s $API/devices -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"Wristband 1","patient_id":"<patient id>"}'

# the device sends a reading
curl -s $API/readings -H "Authorization: Bearer <device token>" -H 'Content-Type: application/json' \
  -d '{"heart_rate":78,"spo2":97,"temperature_c":36.8,"resp_rate":16,"systolic_bp":120,"diastolic_bp":80}'
```

More in [docs/api.md](docs/api.md). The tables are explained in [docs/schema.md](docs/schema.md). The scoring and alert rules are in [docs/news2.md](docs/news2.md).

## How it is built

```
wearable / simulator ──(device token)──► POST /readings ──► Postgres
                                              │
                                   NEWS2 score ► alert rules ► live event
                                              │
nurse dashboard ◄──(staff login, SSE)─────────┘
```

- Staff log in with email and password and get a JWT. Devices use a separate secret token. A staff token cannot be used as a device token, and the other way round.
- A device can only write readings for **its own patient**. The patient is never taken from the request.
- Device tokens are stored as SHA-256 hashes. The real token is shown once, when the device is registered.
- Every reading is scored with NEWS2. The alert rules (one live alert per patient, escalation, reminders) are in [docs/news2.md](docs/news2.md).
- The ward page reads `GET /ward/overview` and refreshes when the server sends an event. It also polls every 10 seconds in case the live link drops.
- Every vital is checked against a believable range before it is saved. Bad readings get a clear error, not silent saving.

## 15-day plan

| Day | What |
|----:|------|
| 1 | Repo setup, Docker Postgres, Go server, health check, config |
| 2 | Database schema and migrations |
| 3 | Staff accounts and login (JWT) |
| 4 | Patients, devices, readings API |
| 5 | NEWS2 scoring engine, tested |
| 6 | Alerts: no duplicates, escalation, acknowledge and resolve |
| 7 | Next.js app, login |
| 8 | Live ward dashboard (server-sent events) |
| 9 | Patient detail page with charts |
| 10 | Device simulator (a Go program) |
| 11 | ESP32 firmware |
| 12 | AI trend explanation and early warning (rules always win) |
| 13 | Audit log and clinical notes |
| 14 | Tests and evals on made-up patient stories |
| 15 | Deploy, demo, final README |

## Safety rules

1. Fake data only.
2. Rules decide alerts. The AI can add concern but can never remove it.
3. A missing or broken sensor is shown as missing, never guessed.
4. Every alert action will be written to an audit log (Day 13).
5. Vitalwatch scores 5 of the 7 NEWS2 parts and assumes the other two. It says so.

## License

MIT
