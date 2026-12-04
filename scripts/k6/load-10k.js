import http from "k6/http";
import { check } from "k6";
import { Trend, Rate, Counter } from "k6/metrics";

const BASE = __ENV.BASE_URL || "http://host.docker.internal:8000";
const ADMIN_ID = "9383b6e2-48f6-11e2-9ba5-001e67112509";

// Чтения интерфейса. Создание карточек в этот прогон не входит:
// тысяча записей в секунду заполнила бы журнал пробными документами.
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

const LABELS = {
  health: "GET /v1/health",
  dev_directory: "GET /dev/directory",
  dev_token: "POST /dev/token",
  profile_admin: "GET /v1/profile, администратор",
  profile_worker: "GET /v1/profile, сотрудник",
  directory: "GET /v1/directory",
  org_map: "GET /v1/org-map",
  types: "GET /v1/document-types",
  subtypes: "GET /v1/subtypes",
  routes: "GET /v1/route-templates",
  docs: "GET /v1/documents?limit=20",
  docs_internal: "GET /v1/documents, внутренние",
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
};

const lat = {};
const fail = {};
const reqs = {};
for (const ep of READS) {
  lat[ep.key] = new Trend(`lat_${ep.key}`, true);
  fail[ep.key] = new Rate(`fail_${ep.key}`);
  reqs[ep.key] = new Counter(`reqs_${ep.key}`);
}

const RATE = 1000;
const MAX_VUS = 10000;
const DURATION = "60s";

export const options = {
  scenarios: {
    mix: {
      executor: "constant-arrival-rate",
      rate: RATE,
      timeUnit: "1s",
      duration: DURATION,
      preAllocatedVUs: MAX_VUS,
      maxVUs: MAX_VUS,
      exec: "hit",
    },
  },
  summaryTrendStats: ["avg", "med", "p(95)", "p(99)", "max"],
  thresholds: {
    http_req_failed: ["rate<1"],
  },
};

function tokenFor(userId) {
  const res = http.post(
    `${BASE}/dev/token`,
    JSON.stringify({ user_id: userId }),
    {
      headers: { "Content-Type": "application/json" },
      tags: { name: "setup" },
      timeout: "10s",
      discardResponseBodies: false,
    },
  );
  const body = res.json();
  if (!body || !body.access_token) {
    throw new Error(`token ${userId}: ${res.status}`);
  }
  return body.access_token;
}

export function setup() {
  const adminToken = tokenFor(ADMIN_ID);
  const dir = http.get(`${BASE}/dev/directory`, {
    tags: { name: "setup" },
    timeout: "30s",
    discardResponseBodies: false,
  });
  const items = dir.json("items") || [];
  const worker = items.find((u) => u.user_id !== ADMIN_ID && (u.roles || []).indexOf("admin") < 0);
  if (!worker) throw new Error("no worker in directory");
  const workerToken = tokenFor(worker.user_id);
  const docs = http.get(`${BASE}/v1/documents?limit=1`, {
    headers: { Authorization: `Bearer ${adminToken}` },
    tags: { name: "setup" },
    timeout: "10s",
    discardResponseBodies: false,
  });
  const page = docs.json();
  const docId = page && page.items && page.items[0] ? page.items[0].id : "";
  if (!docId) throw new Error("no document to read");
  return { adminToken, workerToken, workerId: worker.user_id, docId };
}

function authHeaders(data, who) {
  const token = who === "worker" ? data.workerToken : data.adminToken;
  return {
    Authorization: `Bearer ${token}`,
    "Content-Type": "application/json",
  };
}

export function hit(data) {
  const ep = READS[Math.floor(Math.random() * READS.length)];
  const path = ep.path.replace("{id}", data.docId);
  const params = {
    headers: ep.auth ? authHeaders(data, ep.auth) : { "Content-Type": "application/json" },
    tags: { name: LABELS[ep.key] },
    timeout: "10s",
  };
  let res;
  if (ep.method === "POST") {
    res = http.post(`${BASE}${path}`, JSON.stringify({ user_id: data.workerId }), params);
  } else {
    res = http.get(`${BASE}${path}`, params);
  }
  lat[ep.key].add(res.timings.duration);
  reqs[ep.key].add(1);
  const bad = res.status < 200 || res.status >= 300;
  fail[ep.key].add(bad);
  check(res, { "status 2xx": (r) => r.status >= 200 && r.status < 300 });
}

function round(n) {
  if (n === undefined || n === null || Number.isNaN(n)) return 0;
  return Math.round(n * 10) / 10;
}

function metric(data, name) {
  return data.metrics[name] ? data.metrics[name].values : {};
}

export function handleSummary(data) {
  const httpReqs = metric(data, "http_reqs");
  const failed = metric(data, "http_req_failed");
  const dur = metric(data, "http_req_duration");
  const dropped = metric(data, "dropped_iterations");
  const vus = metric(data, "vus_max");
  const rows = READS.map((ep) => {
    const l = metric(data, `lat_${ep.key}`);
    const f = metric(data, `fail_${ep.key}`);
    const c = metric(data, `reqs_${ep.key}`);
    return {
      key: ep.key,
      name: LABELS[ep.key],
      count: c.count || 0,
      rps: round(c.rate),
      fail_rate: round(f.rate || 0),
      avg_ms: round(l.avg),
      med_ms: round(l.med),
      p95_ms: round(l["p(95)"]),
      p99_ms: round(l["p(99)"]),
      max_ms: round(l.max),
    };
  });
  rows.sort((a, b) => b.p95_ms - a.p95_ms);
  const summary = {
    generated_at: new Date().toISOString(),
    base: BASE,
    target_rps: RATE,
    max_vus: MAX_VUS,
    duration: DURATION,
    achieved_rps: round(httpReqs.rate),
    requests: httpReqs.count || 0,
    fail_rate: round(failed.rate || 0),
    dropped: dropped.count || 0,
    vus_max: vus.max || vus.value || 0,
    avg_ms: round(dur.avg),
    med_ms: round(dur.med),
    p95_ms: round(dur["p(95)"]),
    p99_ms: round(dur["p(99)"]),
    max_ms: round(dur.max),
    rows,
  };
  const out = __ENV.SUMMARY || "/scripts/summary-10k.json";
  return { [out]: JSON.stringify(summary, null, 2) };
}
