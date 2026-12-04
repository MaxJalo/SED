import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";
import { Trend, Rate } from "k6/metrics";

const BASE = __ENV.BASE_URL || "http://host.docker.internal:8000";
const ADMIN_ID = "9383b6e2-48f6-11e2-9ba5-001e67112509";

const READS = [
  { key: "health", method: "GET", path: "/v1/health", auth: false },
  { key: "dev_directory", method: "GET", path: "/dev/directory", auth: false },
  { key: "dev_token", method: "POST", path: "/dev/token", auth: false },
  { key: "profile_admin", method: "GET", path: "/v1/profile", auth: "admin" },
  { key: "profile_worker", method: "GET", path: "/v1/profile", auth: "worker" },
  { key: "directory", method: "GET", path: "/v1/directory", auth: "admin" },
  { key: "org_map", method: "GET", path: "/v1/org-map", auth: "admin" },
  { key: "types", method: "GET", path: "/v1/document-types", auth: "admin" },
  { key: "subtypes", method: "GET", path: "/v1/subtypes", auth: "admin" },
  { key: "routes", method: "GET", path: "/v1/route-templates", auth: "admin" },
  { key: "docs", method: "GET", path: "/v1/documents?limit=20", auth: "admin" },
  { key: "docs_internal", method: "GET", path: "/v1/documents?limit=20&stream_kind=внутренний", auth: "admin" },
  { key: "doc", method: "GET", path: "/v1/documents/{id}", auth: "admin" },
  { key: "tasks", method: "GET", path: "/v1/tasks?limit=20", auth: "admin" },
  { key: "summary", method: "GET", path: "/v1/tasks/summary", auth: "admin" },
  { key: "notes", method: "GET", path: "/v1/notifications", auth: "admin" },
  { key: "calendar", method: "GET", path: "/v1/calendar", auth: "admin" },
  { key: "projects", method: "GET", path: "/v1/project-cards", auth: "admin" },
  { key: "history", method: "GET", path: "/v1/history", auth: "admin" },
  { key: "deputies", method: "GET", path: "/v1/deputies", auth: "admin" },
  { key: "contours", method: "GET", path: "/v1/contour-grants", auth: "admin" },
  { key: "org", method: "GET", path: "/v1/organization-profile", auth: "admin" },
  { key: "tags", method: "GET", path: "/v1/tags", auth: "admin" },
  { key: "cases", method: "GET", path: "/v1/cases", auth: "admin" },
];

const lat = {};
const fail = {};
for (const ep of READS) {
  lat[ep.key] = new Trend(`lat_${ep.key}`, true);
  fail[ep.key] = new Rate(`fail_${ep.key}`);
}
const latBoot = new Trend("lat_boot", true);
const latCreate = new Trend("lat_create", true);
const failCreate = new Rate("fail_create");

const GAP = 8;
const DURATION = "6s";
const VUS = 6;

function scenarios() {
  const out = {};
  READS.forEach((ep, i) => {
    out[ep.key] = {
      executor: "constant-vus",
      vus: VUS,
      duration: DURATION,
      startTime: `${i * GAP}s`,
      exec: "hit",
      env: { EP: ep.key },
    };
  });
  out.boot = {
    executor: "constant-vus",
    vus: 6,
    duration: DURATION,
    startTime: `${READS.length * GAP}s`,
    exec: "boot",
  };
  out.create = {
    executor: "shared-iterations",
    vus: 3,
    iterations: 12,
    startTime: `${(READS.length + 1) * GAP}s`,
    exec: "createDoc",
  };
  return out;
}

export const options = {
  scenarios: scenarios(),
  discardResponseBodies: false,
  thresholds: {
    checks: ["rate>0.90"],
  },
};

function tokenFor(userId) {
  const res = http.post(
    `${BASE}/dev/token`,
    JSON.stringify({ user_id: userId }),
    { headers: { "Content-Type": "application/json" }, tags: { name: "setup" } },
  );
  const body = res.json();
  if (!body || !body.access_token) {
    throw new Error(`token ${userId}: ${res.status} ${res.body}`);
  }
  return body.access_token;
}

export function setup() {
  const adminToken = tokenFor(ADMIN_ID);
  const dir = http.get(`${BASE}/dev/directory`, { tags: { name: "setup" } });
  const items = dir.json("items") || [];
  const worker = items.find((u) => u.user_id !== ADMIN_ID && (u.roles || []).indexOf("admin") < 0);
  if (!worker) throw new Error("no worker in directory");
  const workerToken = tokenFor(worker.user_id);
  const docs = http.get(`${BASE}/v1/documents?limit=1`, {
    headers: { Authorization: `Bearer ${adminToken}` },
    tags: { name: "setup" },
  });
  const page = docs.json();
  const docId = page && page.items && page.items[0] ? page.items[0].id : "";
  return {
    adminToken,
    workerToken,
    workerId: worker.user_id,
    docId,
  };
}

function authHeaders(data, who) {
  const token = who === "worker" ? data.workerToken : data.adminToken;
  return {
    Authorization: `Bearer ${token}`,
    "Content-Type": "application/json",
  };
}

export function hit(data) {
  const ep = READS.find((item) => item.key === __ENV.EP);
  if (!ep) throw new Error(`unknown EP ${__ENV.EP}`);
  let path = ep.path.replace("{id}", data.docId || "missing");
  const name = `${ep.method} ${ep.path}${ep.auth === "worker" ? " worker" : ""}`;
  const params = { tags: { name }, headers: {} };
  if (ep.auth) params.headers = authHeaders(data, ep.auth);
  let res;
  if (ep.method === "POST") {
    res = http.post(
      `${BASE}${path}`,
      JSON.stringify({ user_id: data.workerId }),
      params,
    );
  } else {
    res = http.get(`${BASE}${path}`, params);
  }
  lat[ep.key].add(res.timings.duration);
  const bad = res.status < 200 || res.status >= 300;
  fail[ep.key].add(bad);
  check(res, { "status 2xx": (r) => r.status >= 200 && r.status < 300 });
}

export function boot(data) {
  const headers = authHeaders(data, "admin");
  const batch = http.batch([
    ["GET", `${BASE}/v1/profile`, null, { headers, tags: { name: "boot profile" } }],
    ["GET", `${BASE}/v1/directory`, null, { headers, tags: { name: "boot directory" } }],
    ["GET", `${BASE}/v1/subtypes`, null, { headers, tags: { name: "boot subtypes" } }],
    ["GET", `${BASE}/v1/tags`, null, { headers, tags: { name: "boot tags" } }],
    ["GET", `${BASE}/v1/cases`, null, { headers, tags: { name: "boot cases" } }],
    ["GET", `${BASE}/v1/tasks/summary`, null, { headers, tags: { name: "boot summary" } }],
    ["GET", `${BASE}/v1/notifications`, null, { headers, tags: { name: "boot notifications" } }],
  ]);
  let slowest = 0;
  for (const res of batch) {
    if (res.timings.duration > slowest) slowest = res.timings.duration;
  }
  latBoot.add(slowest);
  check(batch[0], { "boot profile 2xx": (r) => r.status >= 200 && r.status < 300 });
}

export function createDoc(data) {
  const n = exec.scenario.iterationInTest;
  const res = http.post(
    `${BASE}/v1/documents`,
    JSON.stringify({
      type_code: "служебная_записка",
      title: `k6 probe ${n}`,
      body: "Нагрузочная карточка k6, можно удалить.",
      addressee_user_id: data.workerId,
    }),
    {
      headers: Object.assign(authHeaders(data, "admin"), {
        "Idempotency-Key": `k6-${Date.now()}-${n}-${__VU}`,
      }),
      tags: { name: "POST /v1/documents" },
    },
  );
  latCreate.add(res.timings.duration);
  const created = res.status === 200 || res.status === 201;
  failCreate.add(!created);
  check(res, { "created": (r) => r.status === 200 || r.status === 201 });
}

function pick(metric) {
  if (!metric || !metric.values) return null;
  const v = metric.values;
  return {
    avg: round(v.avg),
    med: round(v.med),
    p95: round(v["p(95)"]),
    p99: round(v["p(99)"]),
    max: round(v.max),
  };
}

function round(n) {
  return Math.round((n || 0) * 10) / 10;
}

const LABELS = {
  health: "GET /v1/health",
  dev_directory: "GET /dev/directory",
  dev_token: "POST /dev/token",
  profile_admin: "GET /v1/profile (администратор)",
  profile_worker: "GET /v1/profile (сотрудник)",
  directory: "GET /v1/directory",
  org_map: "GET /v1/org-map",
  types: "GET /v1/document-types",
  subtypes: "GET /v1/subtypes",
  routes: "GET /v1/route-templates",
  docs: "GET /v1/documents?limit=20",
  docs_internal: "GET /v1/documents внутренние",
  doc: "GET /v1/documents/{id}",
  tasks: "GET /v1/tasks?limit=20",
  summary: "GET /v1/tasks/summary",
  notes: "GET /v1/notifications",
  calendar: "GET /v1/calendar",
  projects: "GET /v1/project-cards",
  history: "GET /v1/history",
  deputies: "GET /v1/deputies",
  contours: "GET /v1/contour-grants",
  org: "GET /v1/organization-profile",
  tags: "GET /v1/tags",
  cases: "GET /v1/cases",
  boot: "вход: самый долгий из пачки",
  create: "POST /v1/documents",
};

export function handleSummary(data) {
  const rows = [];
  const keys = READS.map((ep) => ep.key).concat(["boot", "create"]);
  for (const key of keys) {
    const metricName = key === "boot" ? "lat_boot" : key === "create" ? "lat_create" : `lat_${key}`;
    const failName = key === "create" ? "fail_create" : `fail_${key}`;
    const latMetric = pick(data.metrics[metricName]);
    if (!latMetric) continue;
    const count = data.metrics[metricName].values.count || 0;
    const failed = data.metrics[failName] && data.metrics[failName].values ? data.metrics[failName].values.rate : 0;
    rows.push({
      key,
      name: LABELS[key] || key,
      count,
      fail_rate: round((failed || 0) * 100),
      avg_ms: latMetric.avg,
      med_ms: latMetric.med,
      p95_ms: latMetric.p95,
      p99_ms: latMetric.p99,
      max_ms: latMetric.max,
    });
  }
  rows.sort((a, b) => b.p95_ms - a.p95_ms);
  return {
    "/scripts/summary.json": JSON.stringify({
      generated_at: new Date().toISOString(),
      base: BASE,
      vus: VUS,
      duration: DURATION,
      rows,
    }, null, 2),
  };
}
