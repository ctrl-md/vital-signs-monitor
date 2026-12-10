// Tests for the API client. Run with: npm test
// A small fake server stands in for the Go API.

import assert from "node:assert/strict";
import { createServer, type IncomingMessage, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { after, afterEach, before, describe, it } from "node:test";

interface Seen {
  method?: string;
  url?: string;
  auth?: string;
  contentType?: string;
  body: string;
}

let server: Server;
let seen: Seen;
let reply: { status: number; body: string } = { status: 200, body: "{}" };

// api.ts reads the URL when it loads, so set it before importing.
let apiModule: typeof import("./api.ts");

before(async () => {
  server = createServer((req: IncomingMessage, res) => {
    let body = "";
    req.on("data", (chunk) => (body += chunk));
    req.on("end", () => {
      seen = {
        method: req.method,
        url: req.url,
        auth: req.headers.authorization,
        contentType: req.headers["content-type"],
        body,
      };
      res.writeHead(reply.status, { "Content-Type": "application/json" });
      res.end(reply.body);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as AddressInfo;
  process.env.NEXT_PUBLIC_API_URL = `http://127.0.0.1:${port}/`; // trailing slash on purpose
  apiModule = await import("./api.ts");
});

after(() => {
  if (server.listening) server.close();
});

afterEach(() => {
  reply = { status: 200, body: "{}" };
  apiModule.setUnauthorizedHandler(null);
});

describe("api client", () => {
  it("login posts JSON and returns the response", async () => {
    reply = { status: 200, body: JSON.stringify({ token: "t1", staff: { full_name: "Ada" } }) };

    const res = await apiModule.api.login("ada@clinic.com", "supersecret1");

    assert.equal(res.token, "t1");
    assert.equal(seen.method, "POST");
    assert.equal(seen.url, "/auth/login"); // no double slash from the trailing slash
    assert.equal(seen.contentType, "application/json");
    assert.deepEqual(JSON.parse(seen.body), { email: "ada@clinic.com", password: "supersecret1" });
    assert.equal(seen.auth, undefined);
  });

  it("sends the Bearer token", async () => {
    reply = { status: 200, body: JSON.stringify({ staff: { id: "1" } }) };
    await apiModule.api.me("my-token");
    assert.equal(seen.auth, "Bearer my-token");
    assert.equal(seen.method, "GET");
  });

  it("turns the API error message into an ApiError", async () => {
    reply = { status: 401, body: JSON.stringify({ error: "invalid email or password" }) };

    await assert.rejects(apiModule.api.login("a@b.com", "wrong"), (err: unknown) => {
      assert.ok(err instanceof apiModule.ApiError);
      assert.equal(err.status, 401);
      assert.equal(err.message, "invalid email or password");
      return true;
    });
  });

  it("does not break when an error body is not JSON", async () => {
    reply = { status: 502, body: "<html>bad gateway</html>" };

    await assert.rejects(apiModule.api.login("a@b.com", "x"), (err: unknown) => {
      assert.ok(err instanceof apiModule.ApiError);
      assert.equal(err.status, 502);
      assert.equal(err.message, "Request failed (502)");
      return true;
    });
  });

  it("calls the unauthorized handler on 401 only when a token was sent", async () => {
    let calls = 0;
    apiModule.setUnauthorizedHandler(() => calls++);
    reply = { status: 401, body: JSON.stringify({ error: "token expired" }) };

    await assert.rejects(apiModule.api.me("old-token"));
    assert.equal(calls, 1);

    // A failed login has no token, so it must not log anyone out.
    await assert.rejects(apiModule.api.login("a@b.com", "wrong"));
    assert.equal(calls, 1);
  });

  it("does not call the handler for other errors", async () => {
    let calls = 0;
    apiModule.setUnauthorizedHandler(() => calls++);
    reply = { status: 403, body: JSON.stringify({ error: "no access" }) };

    await assert.rejects(apiModule.api.me("t"));
    assert.equal(calls, 0);
  });

  it("loads the ward overview with the token", async () => {
    reply = { status: 200, body: JSON.stringify({ generated_at: "t", patients: [] }) };
    const ov = await apiModule.api.wardOverview("tok");
    assert.deepEqual(ov.patients, []);
    assert.equal(seen.url, "/ward/overview");
    assert.equal(seen.method, "GET");
    assert.equal(seen.auth, "Bearer tok");
  });

  it("acknowledges and resolves an alert, and escapes the id", async () => {
    reply = { status: 200, body: JSON.stringify({ alert: { id: "a/1", status: "acknowledged" } }) };
    const a = await apiModule.api.acknowledgeAlert("tok", "a/1");
    assert.equal(a.status, "acknowledged");
    assert.equal(seen.method, "POST");
    assert.equal(seen.url, "/alerts/a%2F1/acknowledge");
    assert.equal(seen.auth, "Bearer tok");

    reply = { status: 200, body: JSON.stringify({ alert: { id: "a", status: "resolved" } }) };
    await apiModule.api.resolveAlert("tok", "a");
    assert.equal(seen.url, "/alerts/a/resolve");
  });

  it("a second acknowledge gives a clear error", async () => {
    reply = { status: 409, body: JSON.stringify({ error: "this alert was already handled" }) };
    await assert.rejects(apiModule.api.acknowledgeAlert("t", "a"), (err: unknown) => {
      assert.ok(err instanceof apiModule.ApiError);
      assert.equal(err.status, 409);
      return true;
    });
  });

  it("says so when the server cannot be reached", async () => {
    // Port 1 refuses connections.
    process.env.NEXT_PUBLIC_API_URL = "http://127.0.0.1:1";
    // A different query string makes Node load a fresh copy that reads the new URL.
    const spec = "./api.ts?unreachable";
    const fresh = (await import(spec)) as typeof import("./api.ts");
    await assert.rejects(fresh.api.login("a@b.com", "x"), (err: unknown) => {
      assert.ok(err instanceof fresh.ApiError);
      assert.equal(err.status, 0);
      return true;
    });
  });
});
