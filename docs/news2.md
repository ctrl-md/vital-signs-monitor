# NEWS2 and alert rules

NEWS2 is the early warning score used in UK hospitals. Each vital gets 0 to 3 points. The points are added up.

## What Vitalwatch scores

Five of the seven NEWS2 parts: breathing rate, oxygen (SpO2, Scale 1), systolic blood pressure, heart rate, temperature.

The two it cannot measure are assumed: **air** (not extra oxygen) and **alert** (not confused). A real ward must score these. Vitalwatch does not, and says so.

| Level | When |
|-------|------|
| `low` | total 0 to 4 |
| `low_medium` | any single vital scores 3 |
| `medium` | total 5 or 6 |
| `high` | total 7 or more |

## Safety override ("critical")

Some values force `high` even when the total is small, for example SpO2 85 or less, systolic BP 80 or less, heart rate 35 or less or 150 or more, breathing 6 or less or 35 or more, temperature 40.5 or more or 33.0 or less. This is Vitalwatch's own rule on top of NEWS2.

## Missing vitals

A vital that was not measured is listed as missing. It is never guessed and scores 0. The alert message says which ones were not measured.

## Which readings count

A reading may hold only some vitals, so the score uses the newest value of each:

- heart rate, SpO2, breathing (wristband): counted for **15 minutes**
- blood pressure, temperature (taken by hand): counted for **6 hours**

Older values count as missing.

## When an alert is raised

| Situation | What happens |
|-----------|--------------|
| level `low` | nothing |
| no live alert | raise one |
| worse than the live alert | new alert; the old one is closed automatically |
| acknowledged, same or worse, and enough time passed | a reminder alert. Wait: 30 min (high), 1 h (medium), 4 h (low_medium) |
| acknowledged and the patient is now better | nothing |
| otherwise | nothing (no duplicates) |

Alerts are **never closed automatically** because the patient looks better. A nurse resolves them. A backlog reading (older than the newest one saved) never raises an alert.
