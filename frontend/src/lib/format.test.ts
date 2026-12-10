// Tests for the display helpers. Run with: npm test

import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { bed, formatAge, formatBP, formatValue, isStale, summarise, urgentRows } from "./format.ts";
import type { AlertItem, WardRow } from "./types.ts";

function alert(over: Partial<AlertItem>): AlertItem {
  return {
    id: "a", patient_id: "p", level: "high", score: 8, message: "m", status: "open",
    created_at: "2026-01-01T00:00:00Z", acknowledged_by: null, acknowledged_at: null, ...over,
  };
}

function row(over: Partial<WardRow> & { ward?: string; bed?: string }): WardRow {
  return {
    patient: {
      id: "p", identifier: "VW-1", full_name: "Ada", date_of_birth: null, sex: null,
      ward: over.ward ?? "A", bed: over.bed ?? "3", admitted_at: "", active: true,
    },
    vitals: {}, has_data: true,
    score: { score: 0, level: "low", parts: {}, missing: [], critical: [] },
    alert: null, device: null, ...over,
  } as WardRow;
}

describe("formatAge", () => {
  it("reads naturally", () => {
    assert.equal(formatAge(0), "just now");
    assert.equal(formatAge(4), "just now");
    assert.equal(formatAge(5), "5 s ago");
    assert.equal(formatAge(59), "59 s ago");
    assert.equal(formatAge(60), "1 min ago");
    assert.equal(formatAge(125), "2 min ago");
    assert.equal(formatAge(3600), "1 h ago");
    assert.equal(formatAge(3600 + 20 * 60), "1 h 20 min ago");
    assert.equal(formatAge(6 * 3600), "6 h ago");
  });
  it("gives nothing for nonsense", () => {
    assert.equal(formatAge(-1), "");
    assert.equal(formatAge(NaN), "");
  });
});

describe("formatValue and formatBP", () => {
  it("temperature has one decimal, the rest are whole", () => {
    assert.equal(formatValue("temperature_c", 37), "37.0");
    assert.equal(formatValue("temperature_c", 38.46), "38.5");
    assert.equal(formatValue("heart_rate", 72.4), "72");
    assert.equal(formatValue("spo2", 97), "97");
  });
  it("blood pressure", () => {
    assert.equal(formatBP(120, 80), "120/80");
    assert.equal(formatBP(120, undefined), "120/—");
    assert.equal(formatBP(undefined, 80), "—");
    assert.equal(formatBP(undefined, undefined), "—");
  });
});

describe("isStale", () => {
  it("greys out wristband numbers older than two minutes", () => {
    assert.equal(isStale("heart_rate", 120), false);
    assert.equal(isStale("heart_rate", 121), true);
    assert.equal(isStale("spo2", 600), true);
    assert.equal(isStale("resp_rate", 10), false);
  });
  it("does not grey out hand-taken vitals", () => {
    assert.equal(isStale("systolic_bp", 3 * 3600), false);
    assert.equal(isStale("diastolic_bp", 3 * 3600), false);
    assert.equal(isStale("temperature_c", 5 * 3600), false);
  });
});

describe("summarise and urgentRows", () => {
  const rows = [
    row({ alert: alert({ level: "high", status: "open" }) }),
    row({ alert: alert({ level: "high", status: "acknowledged" }) }),
    row({ alert: alert({ level: "medium", status: "open" }), has_data: false }),
    row({}),
  ];
  it("counts", () => {
    assert.deepEqual(summarise(rows), { patients: 4, openAlerts: 2, highAlerts: 1, noData: 1 });
  });
  it("only an open high alert is urgent", () => {
    assert.equal(urgentRows(rows).length, 1);
  });
  it("handles an empty ward", () => {
    assert.deepEqual(summarise([]), { patients: 0, openAlerts: 0, highAlerts: 0, noData: 0 });
  });
});

describe("bed", () => {
  it("copes with missing parts", () => {
    assert.equal(bed(row({ ward: "A", bed: "3" })), "A, bed 3");
    assert.equal(bed(row({ ward: "A", bed: "" })), "A");
    assert.equal(bed(row({ ward: "", bed: "3" })), "Bed 3");
    assert.equal(bed(row({ ward: "", bed: "" })), "No bed set");
  });
});
