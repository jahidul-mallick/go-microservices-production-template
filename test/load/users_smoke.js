// k6 load/performance test for the User Service.
//
//   k6 run -e BASE_URL=http://localhost:8080 -e TOKEN=$JWT test/load/users_smoke.js
//
// Scenarios ramp virtual users to validate latency SLOs under load. Thresholds
// fail the run (and therefore CI) if the p95 latency or error rate regress —
// performance budgets enforced as code. See docs/observability/slo.md.
import http from 'k6/http';
import { check, sleep } from 'k6';
import { Trend, Rate } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const TOKEN = __ENV.TOKEN || '';

const createLatency = new Trend('create_latency', true);
const errorRate = new Rate('app_errors');

export const options = {
  scenarios: {
    // Smoke: a tiny constant load to verify correctness.
    smoke: { executor: 'constant-vus', vus: 2, duration: '30s', tags: { phase: 'smoke' } },
    // Load: ramp up to validate the service holds SLO under sustained traffic.
    load: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '30s', target: 50 },
        { duration: '1m', target: 50 },
        { duration: '30s', target: 0 },
      ],
      startTime: '30s',
      tags: { phase: 'load' },
    },
  },
  thresholds: {
    // Latency SLO: 95% of reads under 200ms, 99% under 500ms.
    'http_req_duration{name:get}': ['p(95)<200', 'p(99)<500'],
    'http_req_failed': ['rate<0.01'], // <1% error budget
    'app_errors': ['rate<0.01'],
  },
};

const headers = () => ({
  'Content-Type': 'application/json',
  ...(TOKEN ? { Authorization: `Bearer ${TOKEN}` } : {}),
});

export default function () {
  // Create
  const email = `load-${__VU}-${__ITER}-${Date.now()}@example.com`;
  const createRes = http.post(
    `${BASE_URL}/api/v1/users`,
    JSON.stringify({ email, full_name: 'Load Test', password: 'supersecret123' }),
    { headers: headers(), tags: { name: 'create' } },
  );
  createLatency.add(createRes.timings.duration);
  const created = check(createRes, { 'create 201': (r) => r.status === 201 });
  errorRate.add(!created);
  if (!created) {
    sleep(1);
    return;
  }
  const id = createRes.json('id');

  // Read (the cache-aside hot path).
  const getRes = http.get(`${BASE_URL}/api/v1/users/${id}`, { headers: headers(), tags: { name: 'get' } });
  check(getRes, { 'get 200': (r) => r.status === 200 });

  sleep(0.5);
}
