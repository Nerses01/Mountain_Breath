// How many requests does one deploy lose? Start this, deploy while it runs,
// read the summary. One deploy per run: the gap is measured from the first
// failure to the last, so two deploys would be reported as one long gap.
//
//   k6 run load/deploy-gap.js                     # then, in another terminal:
//   docker compose -f deploy/docker-compose.yml up -d --force-recreate --no-deps api
//
//   k6 run -e BASE_URL=http://localhost:8081 -e DURATION=90s load/deploy-gap.js
//
// The production laptop has no k6; docs/DEPLOYMENT_HOME.md ("Measure the
// deploy gap") runs this file there in a container.
//
// Unlike catalog-test.js this is not a load test. It asks for something cheap
// at a steady, modest rate, because the question is not "how fast" but "was
// anybody turned away". PLAN_KUBERNETES K4 has to bring the answer to zero.

import http from 'k6/http'
import exec from 'k6/execution'
import { Counter, Trend } from 'k6/metrics'

const BASE = __ENV.BASE_URL || 'http://localhost'
const RATE = 50

const failedRequests = new Counter('failed_requests')
// WHEN each failure happened, in ms since the start. A Trend keeps the
// smallest and largest value it saw, which is exactly the edges of the gap.
const failedAt = new Trend('failed_at_ms')

export const options = {
  scenarios: {
    visitors: {
      // A constant ARRIVAL rate: a new request starts every 20 ms whether or
      // not the earlier ones have finished. With the usual constant-vus, the
      // virtual users would all sit waiting during an outage and send almost
      // nothing, so the worse the gap, the fewer failures would be counted.
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: __ENV.DURATION || '60s',
      // Enough for every request to wait its full 10 s timeout.
      preAllocatedVUs: 100,
      maxVUs: RATE * 12,
    },
  },
  thresholds: {
    failed_requests: ['count==0'], // k6 exits non-zero if a request was lost
    // Requests k6 could not send. Above zero, the numbers are not to be trusted.
    dropped_iterations: ['count==0'],
  },
}

export default function () {
  const startedAt = Date.now() - exec.scenario.startTime
  // Through nginx, the API and the database: the path a customer takes.
  const res = http.get(`${BASE}/api/v1/categories`, { timeout: '10s' })
  if (res.status !== 200) {
    // status 0 = no HTTP answer at all (refused, reset, timed out)
    failedRequests.add(1)
    failedAt.add(startedAt)
  }
}

export function handleSummary(data) {
  const value = (metric, stat) => data.metrics[metric]?.values[stat] ?? 0
  const failed = value('failed_requests', 'count')
  const gap = value('failed_at_ms', 'max') - value('failed_at_ms', 'min')
  const lines = [
    '',
    `  requests sent      ${value('http_reqs', 'count')} (${RATE}/s)`,
    `  failed             ${failed}`,
    `  first to last fail ${failed ? `${(gap / 1000).toFixed(2)} s` : '-'}`,
    `  slowest answer     ${(value('http_req_duration', 'max') / 1000).toFixed(2)} s`,
    `  could not be sent  ${value('dropped_iterations', 'count')}`,
    '',
    '',
  ]
  return { stdout: lines.join('\n') }
}
