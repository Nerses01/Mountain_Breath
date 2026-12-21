import { defineConfig } from '@playwright/test'

// End-to-end tests drive a REAL browser against the REAL stack:
// Chromium → Vite (5173) → Go API (8080) → Postgres (Docker).
// Precondition: the Postgres dev container is running.
//
// With E2E_BASE_URL set, they drive a site that is already running instead,
// and start nothing. The local Kubernetes cluster, for example (PowerShell):
//   $env:E2E_BASE_URL = 'http://localhost:8088'; npm run e2e
// The site needs the seeded catalogue. The tests register accounts and place
// orders, so never point this at the live shop.
const runningSite = process.env.E2E_BASE_URL

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  use: {
    baseURL: runningSite || 'http://localhost:5173',
    // On failure, keep a trace you can open with `npx playwright show-trace`.
    trace: 'retain-on-failure',
  },
  // Otherwise Playwright starts (or reuses) both dev servers itself.
  webServer: runningSite
    ? undefined
    : [
        {
          command: 'go run ./cmd/api',
          cwd: '../backend',
          url: 'http://localhost:8080/health',
          // Locally: reuse your running dev servers. In CI: always start fresh.
          reuseExistingServer: !process.env.CI,
          timeout: 60_000,
        },
        {
          command: 'npm run dev',
          url: 'http://localhost:5173',
          reuseExistingServer: !process.env.CI,
          timeout: 60_000,
        },
      ],
})
