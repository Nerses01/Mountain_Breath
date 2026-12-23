# Mountain Breath — Backlog (the one list)

> **Made 2026-09-03, the day after launch** (mountainbreath.net live,
> CD green — decisions #100/#101), by a full re-read of every plan:
> PROJECT_PLAN Phases 9–11, PLAN_ERA_2's open decision, PLAN_ERA_3
> F1–F6, PLAN_ACCOUNT's deferrals, and every "Questions / to revisit"
> in the learning log since the 2026-08-15 audit.
>
> **This file replaces Phase 11 and the Era III open lists as the one
> home of open work.** The plan documents keep their history and point
> here; an item leaving this file means it shipped (tick it with the
> decision number) or was rejected (strike it with the reason). Anyone
> adds lines anytime — a line is enough; picking an item for work means
> scoping it into a session/phase with a definition of done, as always.
> Sources in parentheses.

---

## 0. Reconciliation — closed since the 2026-08-15 audit, differently or at all

- ~~F1 "Go live"~~ — **shipped 2026-09-02, but not as written.** The
  plan said VPS-or-ISP-unlock, Caddy TLS, port forwarding; reality
  (LIKENET runs CGNAT — no inbound at any setting) forced decision
  #100: home laptop + owned domain + **Cloudflare named tunnel**,
  HTTPS at the edge, zero open ports, CD push over Tailscale.
  Hardening, DNS, `DEPLOY_ENABLED=true`, first automated deploy: all
  done (runbook: DEPLOYMENT_HOME.md). Residue → §1.
- ~~F6 "Drop `products.image_url`"~~ — closed 2026-08-20 by decision
  #99 (migration 000027), before this consolidation.
- ~~"Notification channel when it runs on the real server"~~ — no
  longer parked: the observability trio runs **in prod** since decision
  #101; the channel itself is §1's alerts item.
- **Unblocked by hosting existing**: prerender/SSR for meta and the k6
  re-run were both "behind hosting" — they now have a machine to run
  against (§5).

---

## 1. Go-live residue — the do-next shelf

The gap between "deploys itself" and "operated like you mean it".
Claude's parts shipped on 2026-09-03 (decisions #103–#106 and one `ci:`
chore); the operator checklist at the end — dashboard clicks and
laptop-side files that no commit can do — was worked through on
2026-09-04. **§1 is closed.** Merging `dev` → `master` to carry it is
ordinary practice, not a backlog line.

- [x] **Backups: cron + a tested restore drill** — shipped 2026-09-03
      as decision #103: `deploy/backup.sh` (custom-format dump +
      change-detected uploads archive, parse-verified), `restore.sh
      --drill` (scratch-database restore, row counts against live,
      dropped by an EXIT trap), `mb-backup.timer` with `Persistent=true`
      instead of cron. Rehearsed end to end against the dev stack.
- [x] Off-machine backup copies — #103: rclone → Cloudflare R2 inside
      `backup.sh`; remote dumps age out only after a successful copy
      (runbook 7b; the ad-hoc tailnet `scp` stays the escape hatch).
- [x] **Real SMTP relay** for production mail — decision #104,
      2026-09-03: Resend over SMTP; the mailer gained a conversation
      deadline, port-465 TLS, STARTTLS and a plaintext-credentials
      refusal, all pinned against a scripted relay in tests. Runbook
      step 11.
- [x] **Alerts reach a phone** — decision #105, 2026-09-03: Telegram
      receiver in the prod compose (chat id interpolated from `.env`,
      token as a compose secret file), an HTML message template,
      `deploy/alert.sh` to fire/resolve by hand, and `backup.sh` paging
      its own failures through the same road. Runbook step 12.
- [x] **Google sign-in on prod** — the code was ready since E8; the
      missing piece was a runbook step with the exact redirect URI and
      the consent-screen publish: DEPLOYMENT_HOME.md step 13
      (2026-09-03). Operator part in the checklist.
- [x] `www.mountainbreath.net` — NOT a second tunnel hostname (decision
      #106): the canonical and hreflang tags are built from
      `window.location.origin`, so two hostnames would publish two
      canonical URLs per page. A Cloudflare redirect rule sends www to
      the apex at the edge: DEPLOYMENT_HOME.md step 14 (2026-09-03).
      Operator part in the checklist.
- [x] CI hygiene — the deploy job on `actions/checkout@v5`; the
      Playwright browser cached by the lockfile's Playwright version
      (2026-09-03, `ci:`).

**Your part — all done 2026-09-04.** Each was a runbook step.

1. [x] **Backups on the laptop**: install `mb-backup.timer`, run the
       first `restore.sh --drill`, then the R2 bucket + token +
       `deploy/backup.env` (DEPLOYMENT.md steps 7 and 7b).
2. [x] **Prod is seeded and has an admin** — the one-line check at the
       end of DEPLOYMENT_HOME.md step 8.
3. [x] **Tailnet key expiry disabled** for the laptop (Tailscale console
       → Machines → homeserver → ⋯ → Disable key expiry) — silent CD
       death in ~180 days otherwise.
4. [x] **Telegram**: BotFather token → `deploy/observability/
       telegram.token`, `TELEGRAM_CHAT_ID` → `deploy/.env`, restart
       alertmanager, `alert.sh fire TestAlert` as the proof — **before
       the next master merge**, or that deploy stops at the token check
       (step 12).
5. [x] **Mail**: Resend account, the three DNS records, API key →
       `deploy/.env`, Email Routing for `hive@mountainbreath.net`, a
       password-reset mail to yourself as the proof, then the `_dmarc`
       record (step 11).
6. [x] **Google sign-in**: redirect URI + consent screen published, keys
       → `deploy/.env`, sign in with Google on the live site as the
       proof (step 13).
7. [x] **www**: the CNAME + redirect rule in Cloudflare; `curl -I` shows
       301 to the apex (step 14).

## 2. Launch content (was Era III F3)

**Goal unchanged:** the shop stops being a beautifully-typeset
placeholder. Photography gates most of it.

- [ ] **Photography** — the family's real shot list: jars, combs, the
      meadow, the family. The home hero carries an honest AI stand-in
      since 08-19; every other slot is a designed placeholder.
- [ ] **Image pipeline**, built against the real files: server-side
      thumbnails/resizing on upload, `srcset` + AVIF/WebP, explicit
      dimensions at every `<img>`; a video **poster frame** extracted
      at upload joins here (log 08-20); S3-compatible storage if the
      volume model chafes (P11).
- [ ] **Real prices** in both markets + real shipping rates/threshold —
      data entry by design, not a deploy.
- [ ] **Real contact details** on the Contact page (it still promises
      `hive@mountain-breath.example` and `+374 91 00 00 00`).
- [ ] **Native review of Armenian and Russian copy** — accumulated
      E1.5→E9 + the three mail templates; legal pages and the reset
      email (it lands in strangers' inboxes) first.
- [ ] **Newsletter sender** (E9's other half): compose an issue, send
      to `confirmed AND NOT unsubscribed`, unsubscribe links on the
      schema's permanent tokens; admin-triggered first.
- [ ] Account **data export, human-readable** — the JSON answer keeps
      the promise; decide whether F3's content pass wants an HTML
      rendering (log 08-19).

## 3. Real payments (was Era III F4)

**❄ FROZEN 2026-09-07 (decision #107).** The shop runs on
`bank_transfer` + `cash_on_delivery` with the admin's PATCH as the only
write to `payment_status`. Card acquiring needs an individual
entrepreneur (no Armenian provider contracts with a natural person —
[PAPERWORK_ARMENIA.md](PAPERWORK_ARMENIA.md)), and whether to register
one is the family's open decision. Thaw = that decision; P0 then resumes
from the paperwork checklist, P1–P2 need no contract and could start
earlier against the scripted bank.

**Scoped 2026-09-04 → [PLAN_PAYMENTS.md](PLAN_PAYMENTS.md)** (comparison,
recommendation, phases P0–P4). The lines below stay until each ships.

- [ ] Research + pick: **Idram / Ameriabank vPOS** (the mock's ArCa
      hint) or Stripe if local rails disappoint; sandbox account.
      *Research done 09-04: Stripe rejected (Armenia unsupported);
      recommendation Ameriabank vPOS, Idram later as a second method —
      the pick and the Ameria Business account are P0, the developer's.*
- [ ] Integration as E6's stub anticipated: provider hosts card entry
      (no PANs touch the API), webhook flips `payment_status` through
      F2's write path (#91).
- [ ] Design question to settle at the webhook: same store method, or
      a `payments/events` table so a provider event is its own
      recorded fact, as status transitions got (log 08-18)?
- [ ] Refunds on the same path; `refunded` finally reachable by flow.
- [ ] Checkout's decorative card fields become the provider redirect.
- [x] **While frozen, checkout offers only bank transfer and cash on
      delivery** — decision #109, 2026-09-07: `card` refused by the API
      (`invalid_payment_method`), gone from the page with its stub fields,
      still rendered on historic orders; thaw = one list entry and one
      `PaymentCard` back.
- [x] **Cash and bank transfer as complete flows** — decision #110,
      2026-09-07: dram is the first-visit currency (cash is AMD-only, so
      every offered method works on arrival); the order page and the
      confirmation mail say how to pay (the amount to have ready; the
      account and the purpose line `MB-<id>` from `MB_BANK_*`); a cash
      order marked delivered settles to paid in the same transaction.
- [ ] **Operator hands**: `MB_BANK_RECIPIENT`, `MB_BANK_NAME` and
      `MB_BANK_ACCOUNT` into `deploy/.env` on the laptop, then `up -d api` —
      until then the shop promises the account details by email.

**Paperwork (the family's, not code) → [PAPERWORK_ARMENIA.md](PAPERWORK_ARMENIA.md)**
(IE registration, tax regime in 20 days, FSIB operator registration,
vPOS contract; costs, taxes, days). Code items it produces, all P2–P3:

- [ ] **Fiscal e-receipt per paid order** through the SRC e-HDM web
      service (card and cash orders need one; bank transfer does not);
      receipt number stored on the order, sent with the confirmation.
- [ ] **"Order with obligation to pay"** wording on the final checkout
      button (consumer-law amendments in force since 2026-07-01), in
      all three languages.
- [ ] **Return/withdrawal policy + privacy notice pages** in Armenian
      first; 14-day distance-sale withdrawal with the food exceptions
      once verified; refunds only via the provider, never cash (vPOS
      T&C §16).
- [ ] **Order retention ≥ 3 years** with delivery proof fields (vPOS
      T&C §10) — check the account-deletion anonymisation keeps them.

**Done when:** a sandbox dram moves end to end and the order shows
paid-by-card with no human flipping anything.

## 4. Conversion & convenience — by evidence (was F5 + PLAN_ACCOUNT deferrals)

Each was cut with a written reason; real traffic should prove the
reason wrong before it gets built.

- [ ] **Anonymous carts** (+ merge on login) and anonymous wishlists —
      the biggest funnel-friction item (P11/E8).
- [ ] **Checkout address picker** over the address book (`address_id`);
      wire the per-address `leave_with_neighbour` flag to swap with the
      selection (A4's note, log 08-18).
- [ ] **Apple sign-in** — if the family approves $99/yr; adapter scoped
      in E8's notes (form_post callback, JWT client secret).
- [ ] **Smarter upsell** in the free-shipping banner + the `stackable`
      promo flag — when current behaviour demonstrably misses (E7).
- [ ] **Back-in-stock "Notify me"** (wishlist canvas 08) — deferred
      2026-08-18 (PLAN_ACCOUNT §2 #6).
- [ ] **Apiary pickup** as a delivery method (canvas 09; touches
      checkout pricing) — same deferral.
- [ ] **SMS delivery-day notices** (+374; canvas 10's fourth toggle) —
      same deferral.
- [ ] **Wishlist price-drop / member-offer sender** (canvas 08's rail
      card promises it; the page says "not wired up yet") — same
      deferral.

## 5. Engineering debts & evolution (was F6, updated)

- [x] **BUG: graceful shutdown never ran in production** — found and
      fixed 2026-12-17 (PLAN_KUBERNETES K0), live with the next `master`
      deploy. Docker stops the api with SIGTERM and `main.go` listened
      only for `os.Interrupt`, so every deploy cut the requests in
      progress. Pinned by a test that sends itself a real SIGTERM.
- [x] **BUG: anyone could lock a customer out of sign-in** — found and
      fixed 2026-12-17 (decision #111), live with the next `master`
      deploy. The limiter's key is IP + email, but the api saw nginx's
      address for every visitor, so a stranger's wrong guesses blocked
      the owner's correct password. Forgot-password and the newsletter
      form shared the key, and the fix.
- [x] **A stranger could spend the day's mail** — fixed 2026-12-18
      (decision #114), live with the next `master` deploy. The footer's
      newsletter form mailed any address it was given, Resend's free plan
      sends 100 a day, and about 100 invented addresses would have
      silenced order confirmations until the next day; a password reset
      was the same door for anyone knowing one customer's address. Each
      now gets 20 in any 24 hours, counted in Postgres; order mail keeps
      the rest.
- [x] **The deploy failed at `docker login`** — 2026-12-22, the merge of
      PR #11: the `GH_PAT` token had expired, unnoticed for three months.
      The old containers kept serving. Fixed the same day (decision #121):
      the job pulls with its own `GITHUB_TOKEN`. Delete the `GH_PAT`
      secret once a deploy has passed without it.
- [ ] **A failed deploy leaves new files beside old images**: the copy step
      runs before the login and pull, so a failure after it leaves the new
      Compose file with the old images, and a manual `up` there breaks.
- [ ] **Third-party images on moving tags in production**: the deploy of
      2026-12-22 recreated Postgres and the tunnel although their settings
      had not changed, and left the pinned Prometheus, Grafana and
      Alertmanager alone. So `postgres:17-alpine` and `cloudflared:latest`
      most likely pointed at newer images, and the database restarted on a
      version nobody chose. Pin exact versions and update on purpose.
- [ ] **Production reloads no rule change** (P7 on the laptop): the deploy
      copies `deploy/observability` and runs `up -d`, which leaves
      Prometheus and Alertmanager on the files they started with. K7's
      `APIDown` (`absent()`) waits there for a restart; harmless today,
      because with one listed target it means the same. A `SIGHUP` to both
      after `up -d` reloads them.
- [ ] **Production Alertmanager 0.28 → 0.35**: `chat_id_file` (K7) makes
      its config a plain file, and retires the rendered `configs:` block in
      `docker-compose.prod.yml` with its chat-id half of the entrypoint guard.
- [ ] **Who watches Prometheus?** A stopped Prometheus, or a laptop with no
      power, pages nobody: every alert goes silent together. A `Watchdog`
      alert that always fires, sent to an outside heartbeat service that
      pages when it stops arriving.
- [ ] **Registration has no limit at all**: each call costs the shop a
      bcrypt hash and a user row. `allowAttempt` (#112) fits as it is.
- [ ] **Auth hardening batch**: security headers. *Home decided and the
      safe ones built in K8 (2026-12-22, decision #125):* nginx sends
      `nosniff`, `frame-ancestors 'none'` with `X-Frame-Options`,
      `base-uri`/`object-src`, a Referrer-Policy and a Permissions-Policy
      on every answer, in Compose and the cluster alike. **Left, your
      decision:** **HSTS** belongs to this item, not to a dashboard toggle
      in passing: it would save the extra hop plain http costs since
      09-04, but `max-age` is a promise that is painful to retract. And a
      `Content-Security-Policy` for scripts and styles, which first needs
      the list of every source the pages load. *(Its other half, cleanup
      jobs for expired `sessions` rows and spent reset tokens, was built in
      K6 on 2026-12-22 (decision #123): `api cleanup`, daily. Live once
      the next `master` deploy is out and `mb-cleanup.timer` is
      installed on the laptop, DEPLOYMENT.md step 7.)*
- [x] **Rate limiter to shared storage** — the tripwire fired in K5, the
      day the API ran a second replica: 20 wrong passwords went through
      where the limit is 10. Counted in Postgres since 2026-12-22
      (decision #122), live with the next `master` deploy (migration 29).
- [ ] **OpenAPI spec + generated TS client** — retire hand-maintained
      `types.ts`; the Postman collection is the seed of truth (P11).
- [ ] **Prerender/SSR for meta** — now unblocked; JS-managed tags reach
      only rendering crawlers (E10).
- [ ] **Brand image, the other two surfaces**: `og:image` (a 1200×630
      card; product pages could use the product photo) and an
      `Organization` JSON-LD with `logo` on the home page — the icon set
      (decision #108) covers tabs, home screens and result rows only.
      **Repo social preview** joins here (GitHub → Settings → Social
      preview, 1280×640; UI-only, no API) — the same card serves both.
      Re-shoot `docs/images/` for the README when §2's photography lands;
      the shop and product captures show placeholder tiles (log 09-28).
- [ ] **DB-backed pages/journal** — tripwire: the family needs to edit
      copy without a commit (#77); also repairs journal posts missing
      from the backend sitemap.
- [ ] **Observability round two**: log aggregation, OpenTelemetry
      tracing; **k6 re-run against the laptop** — tighten the 200ms SLO
      the 11.6ms p95 mocks, then find the real breaking point (P10).
- [ ] **Dead i18n keys sweep** — `ordersTitle`, account `title` ("Your
      account"), `addresses.title` ("Address book") and whatever else
      the A-phases orphaned (log 09-02).
- [ ] **Code-split the admin area** (~97 KiB unused JS on customer
      pages per Lighthouse; `import()` so shoppers never download it)
      (session 09-02).
- [ ] **Only-if-measured shelf**, unchanged: Redis, CDN, catalog cache
      headers ("an invalidation bug on layaway"), Terraform/Ansible.
      (Kubernetes left this shelf 2026-12-17 as a learning track → §7.)
- [ ] Watch the unasserted `agentic-browsing` Lighthouse category (E10).
- [ ] **Product editorial fields** (E3): explicit columns/child tables
      vs one JSONB `content` column — the one PLAN_ERA_2 decision still
      open (its §decisions #4).
- [ ] Watch the e2e purchase spec's cart-empty step — flaked once on a
      congested runner (09-02); two more and it earns investigation.
- [ ] **VPS someday**: keep the tunnel (works anywhere) or reinstate
      Caddy from the kept `deploy/Caddyfile` and reclaim #12's
      end-to-end TLS (log 09-02).

## 6. Tripwires & open design questions

Not tasks — questions with a named firing event. When the event
happens, the question gets a session:

| Question | Fires when | Source |
|---|---|---|
| Promo quick-flip: whole-value PUT vs a PATCH write path | a second quick-flip use case appears | log 08-19 |
| `order_status_events` actor column (customer vs admin vs webhook) | F4's webhook becomes the third writer | log 08-19 |
| Mail links use legacy `/orders/{id}` | decide: switch builders to `/account/orders/{id}` or keep legacy paths in emails that outlive URL schemes | log 08-18 |
| Currency display pref is localStorage-only | a real two-devices complaint | log 08-18 (#89) |
| Deleted customer's order lookup (anonymized token on the goodbye screen?) | first support case about an old order from a deleted account | log 08-19 |
| Revoke sessions on admin demotion (UI lags with stale role; API is safe) | first real confusion caused by the lag | log 08-19 |
| Grafana access via `tailscale serve` instead of `ssh -L` | the ssh tunnel dance gets annoying | session 09-03 |

## 7. Learning shelf

- [ ] **Kubernetes → [PLAN_KUBERNETES.md](PLAN_KUBERNETES.md)** — scoped
      2026-12-17, phases K0–K10, on a local k3d cluster; whether
      production moves is K10's decision, not an assumption. On the way
      it closes §5's shared rate limiter (K5) and the expired-session
      cleanup (K6). **K0's code is done** (2026-12-17, decisions
      #111–#113); left: merge it, then measure the deploy gap on the
      laptop (DEPLOYMENT_HOME, "Measure the deploy gap"). **K1 started**
      2026-12-18 (decision #115): the cluster file and the `web` Pod are
      done and the storefront loads at :8088; left: the Break-it answers
      and telling the story without notes. **K2 built** 2026-12-18
      (decision #116): Postgres, the API with its own migrations and the
      seed data run in the cluster; left: its Break-it answers. **K3
      built** 2026-12-21 (decision #118): one command gives the whole shop,
      and all Playwright tests pass against it; left: its Break-it
      answers. **K4 built** 2026-12-21 (decisions #119, #120): releases lose
      no requests, a frozen API is replaced in 38 s; left: its Break-it
      answers. **K5 built** 2026-12-22 (decision #122): two to four API Pods
      that share one login limit, a second node, an autoscaler; left: its
      Break-it answers. **K6 built** 2026-12-22 (decision #123): `api
      cleanup` on a schedule, and a nightly backup that restores itself
      to prove it; left: its Break-it answers, and installing
      `mb-cleanup.timer` on the laptop. **K7 built** 2026-12-22 (decision
      #124): monitoring in the cluster that finds its Pods, kube-state-metrics
      with Helm, and an `APIDown` that also sees an API that does not exist;
      all eight alerts fired on purpose. Left: its Break-it answers. **K8
      built** 2026-12-22 (decisions #125, #126): network policies, the
      `restricted` standard with no exemptions, and the shop served
      through a Gateway; `migrate`, `cleanup` and the backup wait for a
      new Pod's policy. Left: its Break-it answers. **K9 built** 2026-12-23
      (decisions #127, #128): CI checks every manifest, runs the purchase
      journey in a k3d cluster on pull requests and publishes the manifests
      to GHCR; Flux in the lab follows them; the Secrets are encrypted in
      Git with SOPS. Rehearsed end to end against a stand-in registry.
      Left: the real leg (the next three items) and its Break-it answers.
      Next: K10.
- [ ] **Make the GHCR packages public** (K9, decision #127):
      `mountain-breath-api` and `mountain-breath-web` now (GitHub → the
      package → Package settings → Change visibility), and
      `mountain-breath-manifests` after the first `master` run of
      `manifests-publish` has created it. Until then the lab's Flux source
      answers DENIED and the lab keeps the version it has. Production is not
      affected: it logs in either way (#121).
- [ ] **Merge K9 into `master` and watch it arrive**: the pull request runs
      `k8s-e2e` for the first time on GitHub; after the merge,
      `flux --context k3d-mountain-breath get all -A` should show
      `latest@sha256:…` of that commit, and the api Pods run
      `ghcr.io/nerses01/mountain-breath-api:<sha>`, with nothing run
      against the cluster.
- [ ] **Keep a copy of the age private key** off this PC
      (`%APPDATA%\sops\age\keys.txt`, a password manager is right for it).
      The cluster's copy dies with the cluster. Without either, nothing
      encrypted in Git can be read again, and every Secret must be made anew
      with a new key (`sops updatekeys` needs the old one).
- [ ] Flux's failures reach Telegram (K9): with pull-based deploys a
      broken release is silent unless someone looks. The
      notification-controller has a Telegram provider; or a Prometheus rule
      on Flux's metrics.
- [ ] Flux manages its own two objects (`deploy/k8s/flux` inside the
      artifact, one root Kustomization by hand), so a change to the poll
      interval or a pin also arrives by merge.
- [ ] Sign the manifests artifact with cosign in CI; Flux verifies it
      (`spec.verify`) before applying anything.
- [ ] `.github/workflows/ci.yml`: actionlint's four notes, all in older
      steps (the Lighthouse job's and the deploy job's wait loops:
      `a && b || c`, an unused loop variable).
- [ ] **After the next `master` deploy, check the web container** (K8):
      it now runs nginx as uid 101, still on port 80, and adds five
      security headers. Port 80 works because Docker 20.10 and later let a
      container's users bind low ports. `curl -sI` on the live site should
      show `X-Content-Type-Options: nosniff`. If web keeps restarting with
      `bind() to 0.0.0.0:80 failed (13: Permission denied)`, the laptop's
      Docker is older: roll web back (DEPLOYMENT.md step 9).
- [ ] `release.ps1` on a brand-new cluster: a slow Postgres download (3 min
      12 s in K8) can outlast its 300 s wait, and it then writes back the
      *previous* cluster's tag, which names an image the new one lacks.
      (K9: the other brand-new-cluster failure, applying before k3s serves
      the Gateway kinds, is handled: it waits for them. And a new cluster
      now normally starts with `flux/install.ps1`, which retries by itself.)
- [ ] Read-only root filesystems in the cluster (K3's note): `restricted`
      does not require it. nginx would need writable `emptyDir`s for
      `/etc/nginx/conf.d`, `/var/cache/nginx` and `/tmp`.
- [ ] **Memory limits in the production Compose file** (P9 there): one leak
      can still take down Postgres on the laptop. K4 measured the numbers
      for api, web and postgres; the observability services still need
      measuring. (K7, the same versions in the cluster, quiet, with 25
      minutes of data: Prometheus 36 MiB, Grafana 82, Alertmanager 20; the
      cluster's limits are 512, 384 and 128. Prometheus grows with what it
      keeps, so measure it on the laptop, which holds weeks.)
- [x] **A failed migration takes the production API down** (found
      2026-12-18 in K2, older than it): `docker compose up -d` removes the
      old API container before the `migrate` service runs. *Fixed
      2026-12-21 (decision #117):* the deploy job runs `docker compose run
      --rm migrate` first, and stops there if it fails.
- [ ] TypeScript fundamentals (official handbook) + React quick start —
      Phase 3's line, long since absorbed in practice; kept as a
      deliberate study pass through the handbook (P3).
