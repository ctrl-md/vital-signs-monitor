// Tests for the live stream reader. Run with: npm test

import assert from "node:assert/strict";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { describe, it } from "node:test";

import { createSSEParser, runEventStream, toLiveEvent, type LiveStatus } from "./sse.ts";
import type { LiveEvent } from "./types.ts";

describe("SSE parser", () => {
  it("reads an event and ignores heartbeats", () => {
    const got: [string, string][] = [];
    const p = createSSEParser((n, d) => got.push([n, d]));
    p.push(": connected\n\n: ping\n\nevent: reading\ndata: {\"a\":1}\n\n");
    assert.deepEqual(got, [["reading", '{"a":1}']]);
  });

  it("handles pieces that stop in the middle of a line", () => {
    const got: [string, string][] = [];
    const p = createSSEParser((n, d) => got.push([n, d]));
    p.push("event: mess");
    p.push("age\ndata: {\"patient_");
    p.push("id\":\"a\"}\n");
    assert.equal(got.length, 0);
    p.push("\n");
    assert.deepEqual(got, [["message", '{"patient_id":"a"}']]);
  });

  it("handles Windows line endings and several events", () => {
    const got: string[] = [];
    const p = createSSEParser((n) => got.push(n));
    p.push("event: a\r\ndata: 1\r\n\r\nevent: b\r\ndata: 2\r\n\r\n");
    assert.deepEqual(got, ["a", "b"]);
  });

  it("joins several data lines", () => {
    const got: string[] = [];
    createSSEParser((_, d) => got.push(d)).push("data: one\ndata: two\n\n");
    assert.deepEqual(got, ["one\ntwo"]);
  });
});

describe("toLiveEvent", () => {
  it("accepts known events and rejects the rest", () => {
    assert.deepEqual(toLiveEvent("alert", '{"kind":"alert","patient_id":"p1","alert_id":"a1","at":"t"}'), {
      kind: "alert", patient_id: "p1", alert_id: "a1", at: "t",
    });
    assert.deepEqual(toLiveEvent("reading", '{"patient_id":"p1"}'), {
      kind: "reading", patient_id: "p1", alert_id: undefined, at: "",
    });
    assert.equal(toLiveEvent("weird", '{"patient_id":"p1"}'), null);
    assert.equal(toLiveEvent("reading", "not json"), null);
    assert.equal(toLiveEvent("reading", "{}"), null);
  });
});

describe("runEventStream", () => {
  it("reads events, reports status, and reconnects after the server drops it", async () => {
    let connections = 0;
    let sawAuth = "";
    const server = createServer((req, res) => {
      connections++;
      sawAuth = req.headers.authorization ?? "";
      res.writeHead(200, { "Content-Type": "text/event-stream" });
      res.write(": connected\n\n");
      res.write(`event: reading\ndata: {"kind":"reading","patient_id":"c${connections}","at":"t"}\n\n`);
      setTimeout(() => res.end(), 20); // the server closes: the client should reconnect
    });
    await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
    const baseUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;

    const events: LiveEvent[] = [];
    const statuses: LiveStatus[] = [];
    const ctrl = new AbortController();
    const done = runEventStream({
      baseUrl, token: "tok", signal: ctrl.signal,
      onEvent: (e) => { events.push(e); if (events.length === 2) ctrl.abort(); },
      onStatus: (s) => statuses.push(s),
      retryDelayMs: () => 10,
    });
    await done;
    server.closeAllConnections();
    server.close();

    assert.deepEqual(events.map((e) => e.patient_id), ["c1", "c2"]);
    assert.equal(sawAuth, "Bearer tok");
    assert.ok(statuses.includes("live") && statuses.includes("reconnecting"));
  });

  it("stops on 401 and tells the app", async () => {
    const server = createServer((_, res) => { res.writeHead(401); res.end(); });
    await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
    const baseUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
    let unauthorized = 0;
    await runEventStream({
      baseUrl, token: "bad", signal: new AbortController().signal, onEvent: () => {}, onStatus: () => {},
      onUnauthorized: () => unauthorized++, retryDelayMs: () => 5,
    });
    server.close();
    assert.equal(unauthorized, 1);
  });
});
