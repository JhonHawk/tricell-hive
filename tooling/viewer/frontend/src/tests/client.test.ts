import assert from "node:assert/strict";
import test from "node:test";
import {
  AccessClient,
  HttpError,
  type StorageLike,
  TOKEN_KEY,
  takeCode,
  validateIndex,
} from "../api";

const response = (data: unknown) =>
  new Response(JSON.stringify(data), {
    headers: { "X-Hive-Timeline-Revision": "3" },
  });
test("opening code is removed synchronously and exchange is reused with unavailable storage", async () => {
  const location = {
    hash: "#code=one-use&token=ignored",
    pathname: "/",
    search: "",
  };
  let replaced = false;
  assert.equal(
    takeCode(location, {
      replaceState() {
        replaced = true;
      },
    }),
    "one-use",
  );
  assert.equal(replaced, true);
  let calls = 0;
  const access = new AccessClient(
    async () => {
      calls++;
      return response({ token: "test-access" });
    },
    {
      getItem() {
        throw Error("disabled");
      },
      setItem() {
        throw Error("disabled");
      },
      removeItem() {
        throw Error("disabled");
      },
    },
  );
  const opening = access.establish("one-use");
  await Promise.all([opening, opening]);
  assert.equal(calls, 1);
  assert.equal(access.token, "test-access");
});

test("the index validator accepts only protocol 3 with manual retention", () => {
  const valid = {
    protocol_version: 3,
    retention: "manual",
    ttl_seconds: 0,
    timeline_sessions: [],
    repositories: [],
    errors: [],
  };
  assert.doesNotThrow(() => validateIndex(valid as never));
  for (const value of [
    { ...valid, protocol_version: 1 },
    { ...valid, projects: [] },
    { ...valid, excluded_sessions: [] },
    { ...valid, timeline_sessions: undefined },
    { ...valid, ttl_seconds: 86400 },
  ])
    assert.throws(() => validateIndex(value as never));
});

test("direct writes require server revision acknowledgment and preserve the request", async () => {
  const methods: string[] = [];
  const access = new AccessClient(async (_path, options) => {
    methods.push(options?.method ?? "GET");
    return new Response("{}");
  });
  const body = {
    schema_version: 3,
    operation_id: "original-operation",
    expected_version: 1,
  };
  const before = JSON.stringify(body);
  await assert.rejects(
    access.request("/api/timeline/sessions/example", "PATCH", body),
    (error: unknown) =>
      typeof error === "object" &&
      error !== null &&
      "details" in error &&
      (error.details as { code: string }).code === "reload_required",
  );
  assert.deepEqual(methods, ["GET"]);
  assert.equal(JSON.stringify(body), before);
});

// A tab open across `hive view restart`: the server is briefly unreachable
// and comes back with the same token.
function openTab(fetcher: typeof fetch, stored = "kept-access") {
  const items = new Map([[TOKEN_KEY, stored]]);
  const storage: StorageLike = {
    getItem: (key) => items.get(key) ?? null,
    setItem: (key, value) => void items.set(key, value),
    removeItem: (key) => void items.delete(key),
  };
  const access = new AccessClient(fetcher, storage);
  access.establish(null);
  return { access, items };
}
const unreachable = () => Promise.reject(new TypeError("Failed to fetch"));
const settle = () => new Promise((resolve) => setImmediate(resolve));

test("a read the network refuses is retried with backoff and keeps the token", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let calls = 0;
  const { access, items } = openTab(async () => {
    calls++;
    if (calls <= 2) return unreachable();
    return response({ ok: true });
  });
  const read = access.request("/api/index");
  await settle();
  assert.equal(calls, 1);
  t.mock.timers.tick(249);
  await settle();
  assert.equal(calls, 1);
  t.mock.timers.tick(1);
  await settle();
  assert.equal(calls, 2);
  t.mock.timers.tick(500);
  await settle();
  assert.equal(calls, 3);
  assert.deepEqual(await read, { ok: true });
  assert.equal(access.token, "kept-access");
  assert.equal(items.get(TOKEN_KEY), "kept-access");
});

test("a read stops retrying after about four seconds and still keeps the token", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let calls = 0;
  const { access, items } = openTab(async () => {
    calls++;
    return unreachable();
  });
  const read = assert.rejects(access.request("/api/index"), TypeError);
  for (const delay of [250, 500, 1000, 2000]) {
    await settle();
    t.mock.timers.tick(delay);
  }
  await read;
  assert.equal(calls, 5);
  assert.equal(items.get(TOKEN_KEY), "kept-access");
});

test("a read whose headers fetch cannot send fails at once without a retry", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let calls = 0;
  // Like fetch, the fetcher rejects with a TypeError for a header value
  // outside Latin-1, such as one from an edited sessionStorage.
  const { access } = openTab(async (path, options) => {
    calls++;
    return fetch(new Request(`http://127.0.0.1${String(path)}`, options));
  }, "kept-acc\u20acss");
  let failure: unknown;
  const read = access.request("/api/index").catch((error: unknown) => {
    failure = error;
  });
  await settle();
  await settle();
  assert.ok(
    failure instanceof TypeError,
    "the read did not fail before any backoff",
  );
  assert.equal(calls, 0, "a request with headers fetch cannot send was sent");
  await read;
});

test("a 403 and a write are never retried", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let calls = 0;
  const forbidden = openTab(async () => {
    calls++;
    return new Response("{}", {
      status: 403,
      headers: { "X-Hive-Timeline-Revision": "3" },
    });
  });
  await assert.rejects(
    forbidden.access.request("/api/index"),
    (error: unknown) => error instanceof HttpError && error.status === 403,
  );
  assert.equal(calls, 1);

  const methods: string[] = [];
  const writing = openTab(async (_path, options) => {
    const method = options?.method ?? "GET";
    methods.push(method);
    if (method === "GET") return response({ ok: true });
    return unreachable();
  });
  await assert.rejects(
    writing.access.request("/api/timeline/sessions/example", "PATCH", {}),
    TypeError,
  );
  assert.deepEqual(methods, ["GET", "PATCH"]);
});
