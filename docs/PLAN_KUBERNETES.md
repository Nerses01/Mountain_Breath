# Mountain Breath — Plan: Kubernetes (BACKLOG §7)

> **Written 2026-12-17.** The goal is to *learn Kubernetes on a real
> application*, and to let it solve the problems it is actually good at.
> Every "today" claim below was checked against the code that day, and the
> ones marked *measured* were reproduced in throwaway containers on the dev
> PC.
>
> **Nothing here touches the live shop until K10**, with one deliberate
> exception: K0 fixes two bugs that are live now and need no Kubernetes.
>
> **Done when:** the whole shop runs in a cluster from one command, a
> release loses zero requests, and the K10 question (does production move?)
> has a written answer. "No" is a valid answer.

---

## 1. Why, honestly

The backlog's line was *"Kubernetes: only after Compose feels limiting"*.
Compose is not limiting this shop much. The reason to do this is rule #1,
learning, and that is enough. But a learning project teaches best when it
fixes something real, so here is what is wrong today and who fixes it.

### 1.1 Problems found, and what fixes each

| # | Problem today | Evidence | Fixed by | Phase |
|---|---|---|---|---|
| P1 | **Every deploy kills the requests in progress.** Docker stops a container with SIGTERM; [main.go](../backend/cmd/api/main.go) listens only for `os.Interrupt` (Ctrl+C), so the 10-second graceful shutdown never runs in production | *Measured:* `docker stop` → exit code 2, no "shutting down" line. With SIGINT → exit 0, "server stopped cleanly" | **The app**, one line | K0 |
| P2 | **Anyone can lock a customer out of their account.** The login limiter counts by IP + email, but behind nginx every visitor has nginx's IP | *Measured:* wrong guesses from one address, then the owner's *correct* password from another address → `429` | **The app** and nginx | K0 |
| P3 | Each API deploy has a short gap that shows customers `502` | *Measured, 3 deploys at 50 requests/s:* 12, 4 and 18 failed requests over 0.1–0.4 s | Rolling update | K4 |
| P4 | A hung API stays hung. Docker marks it `unhealthy` and does nothing: `restart:` reacts to a process that *exits*, not one that freezes | *Measured:* process frozen for 40 s → `unhealthy`, 0 restarts | Liveness probe | K4 |
| P5 | Rollback means editing image tags by hand ([DEPLOYMENT.md](DEPLOYMENT.md) step 9) | The runbook | `kubectl rollout undo` | K4 |
| P6 | The image and its migrations travel separately: the image from GHCR as `:latest`, the SQL files by `scp` | [ci.yml](../.github/workflows/ci.yml) deploy job | Migrations inside the image | K2 |
| P7 | A changed config may not reach the container: the Alertmanager config needs a manual `--force-recreate` | [DEPLOYMENT_HOME.md](DEPLOYMENT_HOME.md) step 12 | Config names that contain a hash | K7 |
| P8 | A missing secret file is mounted as an *empty directory*, so we wrote guards by hand in two places | `docker-compose.prod.yml`, `ci.yml` | A Pod refuses to start without its Secret, and only that Pod | K7 |
| P9 | No service has a memory limit, so one leak can take down Postgres | No limit in any compose file | Requests and limits | K4 |
| P10 | Expired sessions are never deleted | BACKLOG §5 | CronJob | K6 |
| P11 | GitHub holds seven secrets that exist only so CI can log in to the laptop | `ci.yml`: SSH key, host, user, Tailscale pair, database password, registry token | The laptop pulls instead | K9 |

P3 is small, and that is worth knowing *before* building something to fix
it. P1 and P2 are the serious ones, and Kubernetes fixes neither: it would
send the same SIGTERM and hide clients behind the same kind of proxy.

### 1.2 What Kubernetes will not fix

- **One laptop is still one laptop.** A power cut, a dead disk or an ISP
  outage takes the shop down exactly as before. Surviving a machine needs a
  second machine.
- **Postgres is still a single instance.** Running it in a cluster does not
  replicate it, and the backups stay as necessary as they are now.
- **It has a price**: memory on the laptop and one more system that can
  break. For a one-machine shop, Compose is a reasonable final answer. That
  is why production is a decision at the end (K10), not an assumption.

## 2. The vocabulary, from what you already know

| Kubernetes | In our Compose stack | How to think of it in C++ |
|---|---|---|
| **Pod** | one running container | A process: disposable, with a new identity every time it starts |
| **Deployment** | the `api:` service + `restart:` | A container of *N* interchangeable value objects. You set the size, it constructs and destroys |
| **Service** | the DNS name `api` | A stable reference to a changing set of objects. Callers hold the name, never a Pod |
| **StatefulSet** | the `postgres:` service | Like a Deployment, but the objects have identity: `postgres-0` is always `postgres-0` |
| **PersistentVolumeClaim** | a named volume | A resource that deliberately *outlives* its owner — the opposite of RAII |
| **ConfigMap / Secret** | `environment:`, `.env`, the token file | Constructor arguments, kept outside the class |
| **Job / CronJob** | `migrate:` / the systemd timer | A function that runs once / on a schedule |
| **Probe** | `healthcheck:` | A watchdog timer — unlike Compose, somebody acts when it fires |
| **Namespace** | the compose project name | A namespace |

**The one idea everything rests on is the control loop.** `docker compose
up` is a function call: it compares, acts, returns. Kubernetes is the same
comparison in an endless loop: *desired state* (your YAML) against *actual
state* (what runs), correcting the difference forever. Think of CMake: you
describe targets, not steps, and the tool works out what must change. Now
imagine `cmake --build` running continuously and repairing a deleted
object file by itself. Deleting a Pod and watching it return is that loop.

## 3. Decisions proposed

Recommendations until K1 started; adopted on 2026-12-18 as decision #115 in
the Decisions Log.

| Choice | Recommendation | Why, and what was not chosen |
|---|---|---|
| Where to learn | **k3d on the Windows PC** (k3s running inside Docker) | Created and thrown away in one command. k3s is also what the laptop would run, so nothing is relearned at K10. *Not kind or Docker Desktop's built-in cluster:* both fine, but a different distribution from the target |
| Writing manifests | **Kustomize**, built into `kubectl` | Plain YAML plus structured patches: a base class and overriding fields. *Not Helm for our own code:* it is text templating, closer to the preprocessor. Helm gets used once, to install somebody else's software |
| Postgres | **A hand-written StatefulSet** | The learning is in the volume and the identity. *An operator* (CloudNativePG) hides exactly that; it is on the shelf (§6) |
| Front door | **Keep our nginx**; add Gateway API in K8 | nginx already owns the body cap, caching and SPA fallback. *Not ingress-nginx*, which most tutorials still use: it was retired and its repository archived in March 2026 |
| Shared rate limiter | **A Postgres table** | One more table, not one more server. Redis stays on the only-if-measured shelf |
| Monitoring | **Port our own Prometheus trio by hand** | Teaches discovery and permissions. *Not kube-prometheus-stack:* dozens of objects nobody here wrote, which is rule #2's "magic" |
| Delivery | **Flux** | Small, and reads the Kustomize files we already have. *Argo CD* has a better UI and more job adverts; same idea, heavier |

**Layout:**

```
deploy/k8s/
├── k3d.yaml               # the local cluster, as a file
├── base/                  # what is true everywhere: api, web, postgres…
└── overlays/
    ├── local/             # dev secrets, Mailpit, seed data, small limits
    └── prod/              # written in K10, if the answer is "go"
```

Secret values live in git-ignored `.env.secret` files. The name matters:
`.gitignore` already covers `.env.*`, but **not** `secret.env` (checked).
*Until K9: since then they are encrypted in Git with SOPS (decision #128),
because Flux cannot read a file that is not in the artifact.*

## 4. The phases

One at a time (rule #5). **Size** is how much there is to study, not how
much there is to type. Every phase has a *Break it* step, because
Kubernetes is learned from its failures: predict what will happen, then
look.

| Phase | Result | Size |
|---|---|---|
| **K0** | Two live bugs fixed, app ready for any orchestrator | M |
| **K1** | A cluster, and one Pod you can explain | M |
| **K2** | Postgres, migrations and secrets in the cluster | L |
| **K3** | The whole shop from one command | M |
| **K4** | Releases with no lost requests — *first good place to stop* | L |
| **K5** | Two API replicas that behave as one | M |
| **K6** | Scheduled cleanup and backups | M |
| **K7** | Monitoring that understands Pods — *second good place to stop* | L |
| **K8** | Network rules, no root, a modern front door | L |
| **K9** | The cluster deploys itself from Git | M |
| **K10** | Does production move? A written answer | M |

---

### K0 — Fix the app first (no Kubernetes, ships to the live shop)

**Concepts.** *Signals:* SIGINT is Ctrl+C, SIGTERM is "please exit" from
Docker, systemd and Kubernetes; C++ meets the same pair in `sigaction`.
*Trust boundaries:* a header like `X-Forwarded-For` is a claim by the
sender, believable only when the sender is our own proxy. *Liveness vs
readiness:* "is the process stuck?" and "can it serve right now?" are two
questions with two different reactions.

**Build**
- [x] *(2026-12-17)* Listen for `syscall.SIGTERM` as well as
      `os.Interrupt`. Set `stop_grace_period: 15s` in Compose: Docker's
      default wait is 10 s, the same as our own grace period, so they would
      race.
- [x] *(2026-12-17, decision #111)* Real client address, in two hops. nginx
      takes it from Cloudflare's `CF-Connecting-IP` (even nginx saw only
      `cloudflared`); the API accepts `X-Real-IP` **only** from a trusted
      proxy range, `MB_TRUSTED_PROXIES`. IPv6 visitors count per /64.
- [x] *(2026-12-17, decision #112)* A second limiter budget, per address
      alone: 100 attempts per 10 minutes. The pair address + email never
      notices one address trying one password on many accounts.
- [x] *(2026-12-17)* `/livez` (process only) and `/readyz` (pings
      Postgres, 1 s limit). `/health` stays: Docker, CI and Playwright use
      it.
- [x] *(2026-12-17)* An explicit pool size, `MB_DB_MAX_CONNS`, default 10.
      pgx would take the larger of 4 and the machine's CPU count. Measured
      with `load/catalog-test.js`: p95 of 13.2 ms with 4 connections,
      12.0 ms with 10, 12.4 ms with 12, and never more than 8 in use.
- [x] *(2026-12-17)* [load/deploy-gap.js](../load/deploy-gap.js): 50
      requests/s at a constant rate, reporting every failure, so K4 has a
      "before" to beat.

**The "before"** (dev PC, real Compose file):

| One API deploy | Failed | Gap |
|---|---|---|
| Nothing slow in progress (3 runs) | 5 | 0.38 s |
| A 5-second request in progress | 218 | 4.68 s |
| The same, before the SIGTERM fix | 6, and the slow request was cut | 0.46 s |

The second row is the price of finishing requests properly while Compose can
run only one API at a time (decision #113). It is the best argument for K4 we
have: starting the new process *before* stopping the old one removes the gap
and keeps the slow request.

**Done when**
- ✅ `docker stop` on the API logs "server stopped cleanly" and exits 0, and
  a request in progress at that moment gets its answer.
- ✅ A handler test proves both halves of P2: ten wrong guesses from address A
  do not block address B, and a forged `X-Real-IP` from an untrusted sender
  is ignored.
- ⏳ *Yours:* it is live, and the deploy gap **on the laptop** is written in
  the log ([DEPLOYMENT_HOME.md](DEPLOYMENT_HOME.md), "Measure the deploy
  gap").

### K1 — A cluster, and one Pod you can explain

**Concepts.** The control loop; Pod → ReplicaSet → Deployment; labels and
selectors (a Service finds Pods by *query*, not by a list); namespaces;
the kubectl *context*, which decides which cluster you are talking to.

**Build**
- [x] *(2026-12-18)* Install `k3d` v5.9.0 (`winget install k3d.k3d
      --version 5.9.0 --scope user`). `kubectl` is Docker Desktop's v1.36.1.
- [x] *(2026-12-18)* [deploy/k8s/k3d.yaml](../deploy/k8s/k3d.yaml): one
      node, k3s v1.37.3 pinned, host port 8088. Both ports listen on
      127.0.0.1 only, there is no k3d load balancer, and Traefik is off
      until K8. Its header lists the four commands from nothing to the shop.
- [x] *(2026-12-18)* Ran `web` first by command (`create deployment`,
      `create service nodeport`), deleted it, then wrote the same thing as
      YAML: [namespace.yaml](../deploy/k8s/base/namespace.yaml) and
      [web.yaml](../deploy/k8s/base/web.yaml) (Deployment and Service).
      Applied with plain `kubectl apply -f` at first; K2 brought Kustomize.
      `web` is the ideal first Pod because nginx starts without
      the API on purpose.
- [ ] ⏳ *Yours:* learn the five commands that answer most questions:
      `get`, `describe`, `logs`, `events`, `explain`.

**Seen on the way** (2026-12-18)
- The image has to be copied in with `k3d image import`: the node runs its
  own containerd and cannot see Docker's images. Inside, a name with no
  registry becomes `docker.io/library/mountain-breath-web:local`.
- The GHCR images are private, so the cluster runs the image built here.
  Pulling from GHCR needs a pull secret, which belongs to K2.
- k3d refuses a port mapped to a node while its load balancer is off,
  unless the node filter says `:direct`.
- From an empty machine to the storefront in **27 s** (delete, create,
  import, apply). Idle, the cluster takes **690 MiB** and under a tenth of
  one core.
- nginx logs every visitor as `10.42.0.1`: NodePort traffic gets a new
  source address on its way in. Decision #111's problem in a new place;
  it matters again at K10.
- k3s 1.37 installs the Gateway API's definitions (v1.7.0, standard
  channel) by itself, Traefik or not. See K8.

**Break it**
- Delete the Pod. What comes back, and what changed about it?
- Deploy an image tag that does not exist. Is the old Pod still serving?
- Misspell the Service's selector. Nothing errors. How do you find out?

**Done when** the storefront shell loads at `http://localhost:8088` (its API
calls fail, as expected) and you can tell the story from `kubectl apply` to a
listening port without notes.
- ✅ *(2026-12-18)* `/` and `/shop` answer 200; `/api/v1/categories`
  answers 502, as expected.
- ⏳ *Yours:* the Break-it answers, and the story without notes.

### K2 — State: Postgres, migrations, secrets

**Concepts.** StatefulSet and headless Service; claim → volume → storage
class; Secrets (base64 is *encoding*, not encryption); init containers; and
**there is no `depends_on`**. Kubernetes starts everything at once and
expects each part to retry until its dependency appears.

**Build**
- [x] *(2026-12-18, decision #116)* `api migrate`: a subcommand with the SQL
      files embedded in the binary (`//go:embed`), like the existing `api
      healthcheck`. One image then carries the code *and* the schema it
      needs, which fixes P6 in Compose too: both compose files and CI now
      run the same command.
- [x] *(2026-12-18)* Postgres StatefulSet with its volume, ConfigMap, and a
      Secret generated from `.env.secret`:
      [postgres.yaml](../deploy/k8s/base/postgres.yaml).
- [x] *(2026-12-18)* API Deployment running `api migrate` as an **init
      container**: the API cannot start before its schema is ready, and a
      failed migration leaves the old version serving. Several Pods may run
      it at once, because golang-migrate takes a Postgres lock.
      [api.yaml](../deploy/k8s/base/api.yaml).
- [x] *(2026-12-18)* Seed data as a Job, in the local overlay only. The file
      is mounted, never piped, so the Armenian and Russian text survives.
      This brought Kustomize's base and overlay forward from K3:
      [overlays/local/](../deploy/k8s/overlays/local/).

**Trap, tested:** rolling back to a release that is older than the database
schema makes the stock `migrate` tool fail (`no migration found for version
27`), and an init container that fails blocks the rollback. So `api migrate`
must treat "the database is newer than I am" as success. It gets a test.
*(2026-12-18: that rule was half of it. The usual reason to roll back is a
migration that **failed**, which leaves the database newer* and *marked dirty.
The old release must start there too, or the first Pod restart after the
rollback takes the shop down. Safe because each file runs as one transaction,
so a failed one leaves only its mark.)*

**Seen on the way** (2026-12-18)
- From an empty machine to a seeded shop in **133 s**: Postgres running at
  83 s (a 100 MB download), the API at 125 s. The 42 s between are the
  kubelet's growing pause between retries, the price of no `depends_on`.
- Deleting `postgres-0`: the catalogue failed for about **5 s**, and the API
  reconnected without a restart. New Pod, new address, same claim.
- A release with a broken migration, deployed on purpose: the catalogue
  answered 200 throughout, and `rollout undo` worked. Compose does worse:
  `up -d` removes the old API container *before* it runs the migration, so a
  failed one leaves no API at all (tried with a throwaway project). Fixed in
  the deploy job, 2026-12-21: decision #117.
- `k3d image import` **exits 0 when it fails.** One multi-platform image in
  the list (`postgres:17-alpine`) makes containerd reject the whole archive.
  Read the output for `ERRO`.
- The password is not in the database address. pgx takes it from
  `PGPASSWORD`, as `psql` does, so the address can live in a ConfigMap.
- Every `apply` calls the StatefulSet `configured`, although nothing
  changes. Plain `apply` trips over fields the server fills into the claim
  template; `kubectl diff` asks the server and shows nothing. Believe
  `diff`.

**Break it**
- Delete `postgres-0`. Then delete the *volume claim*. Only one of these is
  a disaster. k3s's default storage class deletes the data with the claim.
- Change the password in the Secret. Why does nothing happen, twice? (Pods
  read it only at start; Postgres applies it only to an empty volume.)

**Done when** the catalogue answers through `kubectl port-forward` with
Armenian names intact, and still does after `postgres-0` is deleted.
- ✅ *(2026-12-18)* Every Armenian and Russian name equals the one in
  `seed.sql`, before and after deleting the Pod.
- ⏳ *Yours:* the Break-it answers.

### K3 — The whole shop from one command

**Concepts.** Base and overlay (begun in K2); generated ConfigMaps whose *name
contains a hash of the content*, so a changed config forces new Pods; cluster
DNS; file ownership on volumes (`fsGroup`).

**Build**
- [x] *(2026-12-21, decision #118)* Turn `nginx.conf` into a template with
      two variables: the DNS server and the API's host name. One file then
      serves Compose and Kubernetes:
      [nginx.conf.template](../frontend/nginx.conf.template).
- [x] *(2026-12-21)* The API's settings as a generated ConfigMap, so a
      changed setting is a rollout:
      [base/kustomization.yaml](../deploy/k8s/base/kustomization.yaml).
- [x] *(2026-12-21)* Volume for `/uploads`, writable by the API's user (uid
      65532).
- [x] *(2026-12-21)* Move `web`'s NodePort from the base to the local
      overlay: a fixed port on the node is a fact about this PC, not about
      the shop.
- [x] *(2026-12-21)* Mailpit in the local overlay, so mail can be seen.
- [x] *(2026-12-21)* Let Playwright target a running site: `E2E_BASE_URL`
      set → do not start the dev servers.

**Trap, tested:** the shipped config names Docker's own DNS server
(`resolver 127.0.0.11`). Without Docker's DNS, pages load but every API call
is a `502`. The official nginx image can fill in the right address at start;
tested with our config, it works. nginx also ignores DNS search suffixes, so
the API needs its full name: `api.mountain-breath.svc.cluster.local`.

**Seen on the way** (2026-12-21)
- From an empty machine to a seeded, working shop in **115 s**.
- *A generated name must not reach a Job.* The seed Job read the `api`
  ConfigMap. A Job's Pod template can never change, so the first edited
  setting would have made every later `apply` fail. The Job now carries its
  own database address. (Applying K3 over a K2 cluster fails the same way,
  once: delete the Job first.)
- *Old generated ConfigMaps stay behind.* `apply` creates and updates, and
  never deletes what has left the files. Flux does (K9).
- *Ready is not the same as answering.* With no probe, a Pod is ready as soon
  as its process has started. The API answered 341 ms later; until then,
  visitors get a 502. That gap is K4's subject.
- `fsGroup` is applied here but not needed: k3s's local disks are writable by
  everyone. A cloud disk belongs to root, and there it is what makes uploads
  work.
- For K8: nginx writes its finished config at start, so a read-only root
  filesystem needs a writable `/etc/nginx/conf.d`.

**Break it**
- Give `web` the short name, `MB_API_HOST=api`. Pages load, the API does
  not. Yet `wget http://api:8080/health` inside the same Pod works. Why?
- Edit a setting in the overlay and apply. What gets replaced, and what is
  left behind? Then edit the `postgres` ConfigMap the same way.
- Delete the `uploads` claim while the API runs. What does Kubernetes do,
  and when does it finish?

**Done when**, starting from an empty cluster, `kubectl apply -k
deploy/k8s/overlays/local` gives a working shop, the Playwright purchase
journey passes against it, and an uploaded photo survives deleting the API
Pod.
- ✅ *(2026-12-21)* All 13 Playwright tests pass against the cluster, and a
  photo was byte-identical after its API Pod was replaced.
- ⏳ *Yours:* the Break-it answers.

### K4 — Releases with no lost requests ⭐

The phase where Kubernetes starts paying: P3, P4, P5 and P9.

**Concepts.** Rolling updates; the three probes; how a Pod stops; requests
(what the scheduler reserves) vs limits (what the kernel enforces);
migrations that old *and* new code can live with.

The stopping sequence deserves a picture, because it is where requests get
lost:

```
Pod marked for deletion ─┬─► removed from the Service … takes a moment to spread
                         └─► SIGTERM to the process … immediate
```

The two arrows race. If the process closes first, traffic still arrives at a
closed door. The fix is a short `preStop` sleep: keep serving until the news
has spread, *then* receive SIGTERM and finish (K0's fix).

**Build**
- [x] *(2026-12-21, decision #119)* `maxUnavailable: 0`, `maxSurge: 1`:
      start the new Pod, wait until it is ready, then stop the old one. This
      closes the gap even with one replica.
- [x] *(2026-12-21)* Readiness on `/readyz`, liveness on `/livez`.
      **Never** check the database in liveness: a one-minute Postgres restart
      would restart every healthy API too.
- [x] *(2026-12-21, decision #120)* Requests and limits from measurement,
      in the table below. Measuring first found a bug in the uploads.
- [x] *(2026-12-21)* Images tagged by commit SHA, never `:latest`:
      [release.ps1](../deploy/k8s/release.ps1) builds, tags, copies in,
      applies and waits. CI has always pushed a SHA tag beside `:latest`.
- [x] *(2026-12-21, in decision #119)* A new rule for migrations: **expand,
      then contract.** For a few seconds two versions share one schema, so a
      column is dropped one release *after* the code stops reading it.

**Before and after** (dev PC, 50 requests/s, API and nginx released together):

| One release | Failed | First to last failure |
|---|---|---|
| K3: rolling, but no probes and no pause | 51 | 1.00 s |
| K4, three in a row | 0, 0, 0 | - |
| K4, with requests still in progress when SIGTERM arrives | 0 | - |

**Memory** (MB of the process's own, under k6 with five 49 MB videos uploaded
at once):

| | Idle | Peak | Request | Limit |
|---|---|---|---|---|
| API, before the upload fix | 9 | **642** | | |
| API | 8 | 26 | 64 Mi | 128 Mi |
| nginx | 9 | 10 | 32 Mi | 128 Mi |
| Postgres | 30 | 65 | 256 Mi | 512 Mi |

**Seen on the way** (2026-12-21)
- *Rolling updates alone do not close the gap.* Kubernetes' defaults already
  start the new Pod first, and K3 still lost 51 requests. What was missing:
  knowing when the new Pod can answer, and a pause before the old one stops.
- *A limit that is too low passes the release.* With 8 Mi the API started,
  became ready and served 50 requests/s. The first video upload killed it.
- *A Job must not name anything a release changes.* The seed Job used the api
  image, whose tag now moves. It waits for `/readyz` instead.
- *`rollout undo` leaves the files and the cluster in disagreement.* The next
  `apply` compares with the last file applied, not with what runs, and can
  mix the two. A second `undo` goes back to the bad version, not one further.
  So: undo to stop the damage, then release properly.
- Reading a container's memory takes care: the total includes file cache,
  which the kernel gives back. Only `anon` in `memory.stat` gets it killed.

**Break it**
- Release a version whose `/readyz` always fails. Who notices? Then
  `kubectl rollout undo`.
- Freeze the API process, as in P4. Time how long until it is replaced.
- Set the API's memory limit to 8 Mi (the request too) and release. Browse,
  then upload a video in the admin. When does the word `OOMKilled` appear?

**Done when** `load/deploy-gap.js` reports **0 failed requests** in three
releases in a row, one of them with a 5-second request in progress; a frozen
API is replaced without help, and a bad release never reaches a customer.
- ✅ *(2026-12-21)* 0 failed in four releases. A frozen API was out of the
  Service after 13 s and answering again after 38 s. A release that never got
  ready, and its undo, cost 0 of 1101 requests.
- ⏳ *Yours:* the Break-it answers.

### K5 — Two replicas that behave as one

**Concepts.** Stateless vs shared state; autoscaling (HPA); draining a
node; disruption budgets; why a volume belongs to one node.

**Where does the API keep state?** Checked:

| State | Where | Safe with two replicas? |
|---|---|---|
| Sessions, carts, orders | Postgres | Yes |
| Overselling protection | Postgres row locks | Yes: they never cared which process asked |
| Google sign-in state | The visitor's cookie | Yes |
| **Rate limiter** | ~~A `map` in memory~~ Postgres, since K5 | ~~No: the limit multiplies by the replica count~~ Yes (decision #122) |
| **Uploaded photos** | A disk | Only while both Pods are on one machine |

The limiter's `std::mutex`-style lock protects threads in one process. Two
replicas are two processes, so the lock has to move to something both can
see.

**Build**
- [x] *(2026-12-22, decision #122)* Limiter in Postgres: one `INSERT … ON
      CONFLICT DO UPDATE … RETURNING` per budget, which makes "add one and
      tell me the total" atomic. Migration 29, keys stored as SHA-256. This
      ships to the live shop as well.
- [x] *(2026-12-22)* The API as 2 to 4 Pods (an HPA on CPU, 70 % of the
      request), web as 2 spread over the nodes, a disruption budget for
      each: at most one Pod sent away at a time.
- [x] *(2026-12-22)* The connection sum, written down in
      [api.yaml](../deploy/k8s/base/api.yaml) beside the HPA: 4 Pods + 1
      during a release, × `MB_DB_MAX_CONNS` 10 = 50 of Postgres's 100.
- [x] *(2026-12-22)* A second k3d node, an agent: [k3d.yaml](../deploy/k8s/k3d.yaml).
      [release.ps1](../deploy/k8s/release.ps1) checks that every node got
      the images.

**Before and after** (dev PC, 20 wrong passwords for one account from one
visitor, limit 10, two API Pods):

| | Refused | Requests per Pod |
|---|---|---|
| K4's limiter, in each process's memory | **0 of 20** | 10 and 10 |
| K5's limiter, in Postgres | 10 of 20, from the 11th on | 9 and 11 |

Fifty simultaneous attempts on one key get the numbers 1 to 50, each once.
Counted the other way, read and then write, the same fifty got a highest
count of **2**: nearly every caller read 0 before anyone wrote.

**Where things landed** on two nodes, without anyone saying where:

| Node | Pods | Disks |
|---|---|---|
| server-0 | both API Pods, one web | uploads |
| agent-0 | Postgres, one web, Mailpit | Postgres's data |

The second node costs 148 MiB (both nodes together, idle, against one).

**Seen on the way** (2026-12-22)
- *Removing `replicas` from the file sets it to 1.* `kubectl diff` showed
  `replicas: 2 → 1`: apply removes a field that was in the last applied
  file, and the default comes back. The HPA then raises it to its minimum.
- *One visitor, two names.* The first try of the "after" row refused only
  from the 16th guess. On its way in, the cluster gives a request the
  address of the node it passed through: `10.42.0.1` through one web Pod,
  `10.42.0.0` through the other. So the limiter counted two visitors, 13
  and 7 guesses. Production does not have this, because nginx believes
  Cloudflare's `CF-Connecting-IP`; with that header sent, the limit held
  at exactly 10. Without a front door that passes on the visitor's
  address, every visitor through one node is one visitor (K1's finding),
  and one visitor through two nodes is two. K8's front door and K10 must
  answer this.
- *An error is not an answer.* If the count cannot be had, the three
  endpoints answer 500: allowing would open the door the limiter guards,
  and 429 would blame the visitor for the database.
- The autoscaler needs a minute after the cluster starts: until
  metrics-server has measured, it logs "no metrics returned" and does
  nothing.

**Break it**
- Delete one API Pod in the middle of a k6 run.
- Drain the node that holds the uploads. Why will the API not move? That is
  the argument for S3-style storage (BACKLOG §2). We note it and do not
  build it here, because the laptop is one node.

**Done when** ten wrong guesses spread over two Pods block the eleventh,
`load/catalog-test.js` stays within its limits while a Pod dies, and the HPA
goes up *and* comes back down.
- ✅ *(2026-12-22)* The 11th guess refused, the guesses split 9 and 11
  between the API Pods (with the visitor's address in `CF-Connecting-IP`,
  as Cloudflare sends it; see "Seen on the way").
- ✅ *(2026-12-22)* One API Pod deleted 40 s into `catalog-test.js`: 0 of
  8,479 checks failed, p95 16.8 ms (limit 200).
- ✅ *(2026-12-22)* The same run took the API above 70 % CPU, and the HPA
  went to 3 Pods (11:33:16). Five and a half minutes later, the load gone
  for five, it went back to 2 (11:38:46): the default stabilization window.
- ⏳ *Yours:* the Break-it answers.

### K6 — Scheduled work and backups

**Concepts.** Job and CronJob; overlap policy; idempotence: a scheduled job
will one day run twice, and that must be harmless.

**Build**
- [x] *(2026-12-22, decision #123)* `api cleanup`: deletes expired sessions
      and spent reset tokens (P10), says how many, and exits. A CronJob
      runs it here ([cleanup.yaml](../deploy/k8s/base/cleanup.yaml)); in
      Compose production, [mb-cleanup.timer](../deploy/systemd/mb-cleanup.timer)
      does, through `docker compose run --rm --no-deps api cleanup`
      (DEPLOYMENT.md step 7).
- [x] *(2026-12-22)* Note in [PLAN_PAYMENTS.md](PLAN_PAYMENTS.md) §2.4: its
      planned in-process ticker would run once *per replica*. Expiring
      abandoned payments should become another `api` verb on this same
      mechanism.
- [x] *(2026-12-22)* Backup CronJob ([backup.yaml](../deploy/k8s/base/backup.yaml)):
      `pg_dump` plus the uploads, onto a disk of its own, by two short
      scripts in [backup/](../deploy/k8s/base/backup/). The ideas of
      `deploy/backup.sh` carry over; the script does not.
- [x] *(2026-12-22)* The restore drill, inside the cluster, into a scratch
      database: **after every backup**, as the container that runs once
      the backup's init container has succeeded. A failed drill fails the
      Job.

**Where it runs.** The backup Pod mounts the uploads disk, so it runs on
the node that holds it, and its own new disk was made there too. Nobody
wrote a node name.

**Seen on the way** (2026-12-22)
- *A Job's template is frozen; a CronJob's is not.* The CronJob takes a
  new image tag at every release, and only its next Job uses it: none of
  the seed Job's K3/K4 trouble.
- *`kubectl patch` changes the cluster, not the files.* Setting the cleanup
  to every minute for the test was a patch; the next `apply` put `0 4 * *
  *` back, because the file says so.
- *"configured" is not "changed".* `apply` reported five objects as
  configured with no file changed; `kubectl diff` showed nothing. The word
  means a patch was sent.
- *Cron times are UTC unless told otherwise.* k3s's controller runs in
  UTC, so `30 3 * * *` alone would be 07:30 in Yerevan. `timeZone` fixes
  it, and the API server refuses a zone it does not know.
- *The laptop's half was rehearsed against the production Compose file*,
  in a throwaway project: `cleanup done expired_sessions=1`, then 0 on the
  second run, nothing left behind.

**Break it**
- Make the backup fail. Does anything tell you? (Not until K7.)
- Let one run last longer than the schedule's interval.

**Done when** an expired session disappears on schedule, and a dump made by
the CronJob passes the restore drill with matching row counts.
- ✅ *(2026-12-22)* With the schedule set to every minute, the CronJob made
  a Job at 12:01:00 by itself: `expired_sessions=1 spent_reset_tokens=2`,
  and the 7 live sessions untouched.
- ✅ *(2026-12-22)* A backup from the CronJob's template, in 9 s: restored
  6 products, 264 orders, 10 users, schema 29, the same as live; the
  uploads archive reads back 1 file of 1. A second run found the uploads
  unchanged and wrote no new archive; its drill passed too.
- ⏳ *Yours:* the Break-it answers.

### K7 — Monitoring that understands Pods

**Concepts.** Finding targets instead of listing them; permissions (RBAC),
because Prometheus must *ask* the cluster which Pods exist; the difference
between "a target is down" and "there is no target".

**Build**
- [x] *(2026-12-22, decision #124)* Prometheus with Pod discovery
      ([monitoring/prometheus.yml](../deploy/k8s/base/monitoring/prometheus.yml))
      and the smallest set of permissions that works: a Role in this
      namespace allowing `list` and `watch` on Pods, nothing else
      ([prometheus.yaml](../deploy/k8s/base/prometheus.yaml)). Alertmanager
      and Grafana from the files we already have: `deploy/observability`
      got a kustomization.yaml that offers its files as ConfigMaps, so the
      cluster and Compose read one copy of the rules, the Telegram message
      and the dashboard.
- [x] *(2026-12-22)* kube-state-metrics, installed with Helm by
      `release.ps1` ([values](../deploy/k8s/kube-state-metrics.values.yaml),
      chart 9.2.0 pinned): one namespace, a Role, and six of the chart's 28
      default collectors. The default list includes `secrets`, and the right
      to list Secrets is the right to read them. It feeds `PodRestarting`,
      `BackupFailed`, and `ScheduledJobFailed` for the cleanup
      ([cluster-alerts.yml](../deploy/k8s/base/monitoring/cluster-alerts.yml)),
      and `KubeStateMetricsDown` watches it.
- [x] *(2026-12-22)* Telegram token **and chat id** as a Secret, made by
      `release.ps1` from the git-ignored `overlays/local/.env.telegram`, not
      by Kustomize: a missing file would stop the whole `apply`, and P8 is
      about stopping one Pod. Alertmanager 0.35 in the cluster (production:
      0.28), because it reads the chat id from a file too, so its config is
      a plain file in Git. Every config has a hashed name (P7).
- [x] *(2026-12-22)* Dashboard panels that sum across Pods: the DB pool
      summed, as Postgres counts it; orders as `sum(increase(…[$__range]))`,
      not a per-process counter that restarts at 0 with every release;
      goroutines one line per instance, named by Pod; and a new "API
      instances answering" panel, `sum(up) or vector(0)`, which says a red 0
      where it would have said "No data".

**Where it runs.** Prometheus, Grafana and kube-state-metrics on whichever
node had room; Prometheus's 2 GiB disk was made on the node of its first
Pod (K5's rule again). Grafana keeps nothing: it is read-only, with
anonymous viewers and no login, so it has no password to keep. Reached with
`kubectl port-forward` on 13000 (Grafana), 19090 (Prometheus) and 19093
(Alertmanager).

**Seen on the way** (2026-12-22)
- *A port-forward that cannot bind fails quietly, and the port may already
  be a tunnel to production.* The first Grafana check went to 3001, where an
  SSH tunnel to the laptop's Grafana was listening. `kubectl port-forward`
  exited, its error went nowhere, and six requests reached production: two
  of them a failed `admin` login, all refused, nothing changed. The lab's
  ports are now in the 1xxxx range, and a check sends nothing until the
  port-forward says "Forwarding from".
- *A range function keeps seeing a series after its source is gone.* With
  kube-state-metrics stopped, `PodRestarting` kept firing: `increase(…[15m])`
  still had the samples from before. An instant query (`up == 0`) loses
  them at once.
- *An alert's `for` must outlast the gap between runs.* With the backup
  scheduled every minute for the drill, `BackupFailed` went pending and back
  every minute: the next run started 20 s after the failure, and a running
  backup is not a failed one. On the real daily schedule it fired after 61 s.
- *P8, both halves.* Without the Secret: `MountVolume.SetUp failed for
  volume "telegram" : secret "telegram" not found`, only on Alertmanager.
  With it: the same Pod started by itself, no restart and nothing deleted,
  as soon as its image was pulled.
- *Even the Pods' identity is a permission.* `kubectl auth can-i` as each
  account: `prometheus` may list Pods only; `kube-state-metrics` its six
  kinds; the `default` account every other Pod uses may do nothing.

**Break it**
- Scale the API to zero. **`APIDown` stays silent.** The rule is `up == 0`,
  but a Pod that no longer exists has no `up` at all. The rule needs
  `absent()`. A green dashboard over a missing service is the lesson of this
  phase.
  *Measured 2026-12-22:* with `up == 0`, 105 s at zero Pods: the shop
  answered 502, no `up` series existed, and the rule said `inactive`,
  health `ok`. With `absent(up{job="mountain-breath-api"} == 1)`, the same
  outage was pending at the first evaluation and firing 60 s later.

**Done when** all the existing alerts plus `PodRestarting` and
`BackupFailed` have each been triggered on purpose and seen in Alertmanager,
and a config change reaches its Pod with no manual step.
- ✅ *(2026-12-22)* All eight fired on purpose and were in Alertmanager:

  | Alert | How | Firing |
  |---|---|---|
  | APIDown | API scaled to zero | 12:34:15 |
  | PodRestarting | `crictl stop` on an API container | 12:37:37 |
  | BackupFailed, ScheduledJobFailed | both CronJobs' commands replaced by a failing one | 12:39:39, 12:39:54 |
  | DBPoolSaturated | 30 users on the catalog while a loop locked `products` 0.8 s at a time: 1.4 s/s of waiting per Pod | 12:42:27 |
  | HighErrorRate | the limiter's table renamed: logins answered 500, 0.9/s | 12:43:12 |
  | KubeStateMetricsDown | kube-state-metrics scaled to zero | 12:47:02 |
  | SlowRequests | the same lock: p95 1.5 to 2.4 s | 12:47:17 |

  A backup and a cleanup started by hand resolved theirs 16 and 31 s after
  they finished; the backup's restore drill passed under the lock. Sending
  to Telegram failed with 404, as it should with the placeholder token.
- ✅ *(2026-12-22)* A config change reached its Pods with no manual step:
  the new `APIDown` rule, a template and a dashboard became three new
  ConfigMap names, and `apply -k` alone replaced Prometheus, Alertmanager
  and Grafana. Prometheus loaded the new rule. (In Compose production, the
  same change waits for someone to restart Prometheus: BACKLOG.)
- ⏳ *Yours:* the Break-it answers, and, if you want the lab on your phone,
  the real values in `.env.telegram`.

### K8 — Lock it down, and a modern front door

**Concepts.** Network policies (by default every Pod can reach every Pod,
just as every container can today); Pod Security Standards; Gateway API, the
successor to Ingress: one object for the door, separate objects for the
routes.

**Build**
- [x] *(2026-12-22, decision #125)* Deny all traffic, then allow only the
      real arrows ([base](../deploy/k8s/base/network-policies.yaml),
      [local](../deploy/k8s/overlays/local/network-policies.yaml)). Each
      arrow inside the namespace is allowed once, by the Pod that receives
      it: web from Traefik; the API from web and Prometheus; Postgres from
      the API, the backup and the cleanup; Prometheus from Grafana;
      Alertmanager and kube-state-metrics from Prometheus; Grafana from
      nobody. Going out, every Pod may use DNS and this namespace. Beyond
      that: the API may reach public addresses on 443, 465 and 587 (Google,
      a real mail server), Alertmanager public 443 (Telegram), and
      Prometheus and kube-state-metrics the Kubernetes API on 6443. The local
      overlay adds Mailpit from the API, and the seed Job's two arrows. k3s
      enforces them with the kube-router built into it.
- [x] *(2026-12-22)* `restricted` enforced on the namespace
      ([namespace.yaml](../deploy/k8s/base/namespace.yaml)), pinned to
      v1.37, with warnings at `latest` to show what a newer version would
      refuse. Every workload now sets a non-root numeric user, no privilege
      escalation, all capabilities dropped and the RuntimeDefault seccomp
      profile. Four images ran as root and got a user: Postgres its own
      (70), Mailpit `nobody`, the seed Job 70, and nginx 101
      ([Dockerfile](../frontend/Dockerfile): pid file in /tmp, its cache and
      `conf.d` handed to it, `USER 101`). **Departure from this plan:**
      nginx stays on port 80. The web Pod sets the one safe sysctl for it,
      `net.ipv4.ip_unprivileged_port_start=0`, which `restricted` allows,
      and Docker already sets the same in every container (measured: 0 in
      Docker and in a k3d Pod). So production's Compose files, Caddy and the
      Cloudflare tunnel's target `web:80` stay as they are.
- [x] *(2026-12-22)* Gateway and HTTPRoute through the Traefik that ships
      with k3s. [k3d.yaml](../deploy/k8s/k3d.yaml) no longer switches it off,
      and copies [traefik-config.yaml](../deploy/k8s/traefik-config.yaml)
      into the server's manifests folder before k3s starts: it turns on
      Traefik's Gateway provider, off by default in the chart, and leaves
      out the chart's own Gateway. The door
      ([gateway.yaml](../deploy/k8s/overlays/local/gateway.yaml)) is the
      overlay's; the route ([routes.yaml](../deploy/k8s/base/routes.yaml))
      is the base's and sends everything to nginx. The NodePort is gone:
      8088 now reaches node port 80, where k3s's ServiceLB hands it to
      Traefik. The Gateway API definitions came with k3s; nothing was
      installed twice.
- [x] *(2026-12-22)* Security headers in one place: nginx, which every
      request passes in Compose and in the cluster alike
      ([nginx.conf.template](../frontend/nginx.conf.template)). `nosniff`,
      `frame-ancestors 'none'` with `X-Frame-Options: DENY`, `base-uri` and
      `object-src`, a Referrer-Policy and a Permissions-Policy, on errors
      too. `add_header_inherit merge` (nginx 1.29.3) keeps them on `/assets/`
      and `/uploads/`, which have headers of their own. Without it those two
      lose all five: tried. **Left to you** (BACKLOG §5): HSTS, a promise
      browsers keep for its whole `max-age`, and a script and style CSP.
- [x] *(2026-12-22, decision #126)* Found by the policies, and fixed: `api
      migrate`, `api cleanup` and the backup script wait up to 15 s for
      Postgres instead of failing at once ([dbwait.go](../backend/cmd/api/dbwait.go)).
      See "Seen on the way".

**Where it runs.** Traefik and its ServiceLB Pods live in `kube-system`,
installed and upgraded by k3s, not by us. Its Gateway is ours, in
`mountain-breath`. The cluster has to be created again for K8: the port
mapping and Traefik are fixed at creation, and the seed Job's Pod template
changed, which a Job never allows.

**Seen on the way** (2026-12-22)
- *A new Pod is refused for its first moment.* The first backup and cleanup
  under the policies failed with "connection refused" from Postgres, though
  their labels were right and the seed had got in. kube-router adds a new
  Pod's address to the allowed list a moment *after* the Pod starts:
  measured, one refused try, then through about half a second later.
  Programs that wait (the seed, nginx) never noticed. Programs that connect
  first thing lost every time. In a Job, each retry is a new Pod with a new
  address, which meets the same moment, so the CronJobs could never succeed.
  The API's `migrate` restarted once in every new Pod, a 10 s back-off per
  release. Kubernetes' NetworkPolicy documentation says exactly this:
  connectivity may lag a Pod's start, so wait for what you need. Now each
  log shows `database answered after=509ms refused_tries=1` and no restart.
- *The front door answers K5's question.* Through the Gateway, nginx's peer
  is always Traefik's Pod, whichever web Pod answers. 12 wrong passwords
  split 6 and 6 between the two web Pods were refused from the 11th, as
  they should be (K5 had counted two visitors). Every lab visitor is
  Traefik's one address, but the lab has one visitor. For K10: a
  `CF-Connecting-IP` header passes through Traefik unchanged and nginx
  believes it, so production keeps its per-visitor count. In the lab,
  anyone who reaches 8088 could set that header; only this PC can.
- *The policy refuses, it does not drop.* A blocked connection fails in
  0.01 s with "connection refused", not after a timeout: kube-router
  rejects. Some other network plugins drop instead, which is why
  `waitForDatabase` gives each try 2 s at most.
- *Traefik listens on 8000, not 80.* A Gateway listener names the port
  Traefik itself listens on inside its Pod, which its Service maps from 80.
  With port 80 the Gateway would never be ready.
- *`kubectl debug` adds a container to a running Pod*, sharing its network,
  so the Pod's policies apply to it; `--profile=restricted` makes it obey
  the Pod Security rules. That is how the API's arrows were tested, in an
  image that has no shell.
- *`apply` says "configured" about objects that did not change.* kubectl
  compares with its own note of the last file. For lists the server fills
  with defaults (`protocol: TCP` on a policy port, `weight: 1` on a route),
  it sends the whole list again every time. `kubectl diff`, which asks the
  server, is empty.
- *On a brand-new cluster the first release can time out.* Two nodes
  downloaded Postgres at once (3 min 12 s), and the API waited for it past
  `release.ps1`'s 300 s. Run it again. The script then also writes back the
  *previous* cluster's tag (BACKLOG).
- *A YAML anchor stops at `---`.* Each document is parsed on its own, so the
  API's and Alertmanager's internet block is written out twice.
- k3d 5.9.0 on Windows refuses its own `k3s-manifests/` shortcut in `files:`
  ("destination path is not correct"); the absolute path inside the node
  works.

**Break it**
- Start a stray Pod and try to reach Postgres.
- Route `/api` straight to the API, skipping nginx, and upload a video over
  a slow connection. **Tested without a cluster:** a body that takes 8 s to
  arrive gets `400` after 5 s directly (the server's `ReadTimeout`), but
  succeeds through nginx, which collects the body first. nginx has been
  hiding that limit. Do not remove it casually.

**Done when** the stray Pod cannot reach the database, none of our workloads
needs an exemption from `restricted`, and the shop is served through the
Gateway.
- ✅ *(2026-12-22)* The stray Pod of this morning, `kubectl run stray
  --image=postgres:17-alpine`, is now refused before it starts: four
  `restricted` violations, each named. Given a compliant security context,
  it starts and gets nothing: Postgres "no response", the API's metrics,
  Prometheus and nginx "connection refused"; only DNS answers. The same
  from the `default` namespace.
- ✅ *(2026-12-22)* No workload needs an exemption: a cluster built from
  the files, with kube-state-metrics from Helm, had no `FailedCreate`.
  From inside an API Pod: Postgres, Mailpit, Google on 443 and Gmail on 587
  open; Prometheus, Grafana, the Kubernetes API and plain HTTP refused.
  Prometheus still discovers and scrapes all three targets, Alertmanager
  reached Telegram (404, the placeholder token), and the backup drill
  passed.
- ✅ *(2026-12-22)* Served through the Gateway (`Programmed`, route
  `Accepted` and `ResolvedRefs`), the web Service plain ClusterIP. All 13
  Playwright tests pass against it, their order mails arrive in Mailpit,
  and two releases under `load/deploy-gap.js` lost 0 of 7,500 and 0 of
  10,001 requests (slowest 0.03 s): K4 holds through the new door.
- ⏳ *Yours:* the Break-it answers.

### K9 — The cluster deploys itself

**Concepts.** Push vs pull. Today CI *reaches into* the laptop, which needs
a VPN, an SSH key and long timeouts. With GitOps an agent inside the cluster
*pulls* what it should be. It is the same inversion as the Cloudflare tunnel
(decision #100), applied to deploys. *Drift:* manual changes are undone, the
control loop applied to the whole system.

**Build**
- [x] *(2026-12-23)* CI validates every manifest: the `manifests` job, on
      every push. `flux build kustomization --dry-run` builds exactly what
      Flux would apply (the overlay plus `flux-only/`) with Flux's own code,
      no cluster and no key: encrypted values come out as `**SOPS**`.
      kubeconform checks the result strictly against Kubernetes 1.37's
      schemas, and the Gateway, HTTPRoute and Flux kinds against the
      CRDs-catalog project's. A misspelled `replicaz` fails with its path.
      Both tools are pinned, kubeconform and k3d by their published
      checksums.
- [x] *(2026-12-23)* CI starts a k3d cluster on pull requests and runs the
      purchase journey in it: `k8s-e2e`, the same
      [k3d.yaml](../deploy/k8s/k3d.yaml), images built and imported,
      throwaway Secrets (CI never holds the key), then all 13 Playwright
      tests against :8088. Rehearsed on this PC in a second cluster: shop
      up in 266 s, 13 passed.
- [x] *(2026-12-23, decision #127)* CI publishes the manifests: on green
      `master`, `manifests-publish` stages `deploy/k8s`,
      `deploy/observability` and `backend/seed` in the repository's layout,
      writes the version component naming the images just pushed for the
      same commit ([write-release.sh](../deploy/k8s/write-release.sh)), and
      pushes `ghcr.io/nerses01/mountain-breath-manifests:<sha>`, then moves
      `latest` to it. One run at a time, so two merges in a row cannot leave
      `latest` on the older. Nothing is committed back.
- [x] *(2026-12-23)* Flux in the local cluster follows that artifact
      ([deploy/k8s/flux](../deploy/k8s/flux)): an OCIRepository polled every
      2 minutes, and a Kustomization `shop` that applies
      `overlays/local` with the `flux-only` component added, undoes drift
      every 5 minutes, and counts as Ready when api, web and Postgres are
      healthy. `prune` deletes what a new version drops, except the
      namespace and the three volume claims, which say
      `kustomize.toolkit.fluxcd.io/prune: disabled`; deleting the
      Kustomization itself orphans the shop instead of deleting it.
      kube-state-metrics moved from `helm` on this PC to a HelmRelease that
      ships with every release. [install.ps1](../deploy/k8s/flux/install.ps1)
      turns a new cluster into a Flux-run one. [release.ps1](../deploy/k8s/release.ps1)
      stays, for a working tree that is not on master, and refuses while
      Flux is in charge.
- [x] *(2026-12-23, decision #128)* Secrets encrypted in Git with SOPS
      ([flux-only/](../deploy/k8s/overlays/local/flux-only),
      [.sops.yaml](../.sops.yaml)), for one age key whose private half is in
      `%APPDATA%\sops\age\keys.txt` and in the cluster's `sops-age` Secret,
      never in Git. Only the values are encrypted; names and labels stay
      readable. Flux decrypts inside the cluster, `release.ps1` on this PC
      into a pipe. The lab got a new random password on the way, generated
      inside that pipe and never shown; `.env.secret`, `.env.telegram` and
      their examples are retired.

**Where it runs.** Flux's three controllers (source, kustomize, helm) live
in `flux-system`, with network policies of their own. Its two objects,
`source.yaml` and `shop.yaml`, are applied by hand once per cluster;
everything else arrives through them. Nothing in the cluster listens for
CI: the source controller asks GHCR. For K10 the same files would serve a
cluster on the laptop, which then needs no SSH deploy job.

**Seen on the way** (2026-12-23)
- *The packages on GHCR are private.* An anonymous pull of the api image
  gets 401. Production's deploy logs in with the job's own token (#121); a
  cluster that pulls on its own has no such token. Making the three
  packages public needs nothing in the cluster, which is decision #127's
  premise. Until then the lab's source answers DENIED.
- *A failing source leaves the shop alone.* With the source DENIED, the
  Kustomization kept the artifact it had, stayed Ready, and the shop kept
  serving. Flux never deletes for lack of news.
- *age 1.4 makes post-quantum keys by default* (`age1pq1…`, 1,959
  characters). Tested first that Flux 2.10's decryption reads them: a probe
  Secret came out `decrypted-fine`. Kept: these files stay in a public
  history for good.
- *sops matches `path_regex` against the path as Windows spells it*, with
  backslashes; the rule accepts both separators.
- *`prune: true` has a second edge.* By default, deleting the Kustomization
  deletes everything it ever applied, the shop's volumes with it.
  `deletionPolicy: Orphan` turns that off.
- *`wait: true` would have lied.* On a new cluster the backups claim stays
  Pending until the first 03:30 backup uses it, so a release would show as
  failed for hours. Named health checks instead.
- *A new k3s serves the Gateway kinds 47 s after it starts.* Found when the
  CI job was rehearsed on this PC: `kubectl apply` failed for the Gateway
  and its route, "no matches for kind". Flux would just retry a minute
  later; kubectl does not. CI and `release.ps1` now wait for the two kinds
  (`kubectl wait --for=create`, kubectl 1.31 and later).
- *GitHub's default `bash` has no `pipefail`.* `flux build | kubeconform`
  would pass on a failed build, since kubeconform finds nothing wrong with
  empty input. Naming `shell: bash` adds it.
- *Flux took over the hand-made Helm release* as revision 4, an upgrade,
  not a second installation.
- *`kubectl apply` over Flux's objects warns, once per object.* Flux applies
  server-side, where the API server records who owns each field; client-side
  `apply` keeps its own note of the last file in an annotation, and adds it.
- Times: a new cluster to a released shop through `install.ps1` 319 s,
  mostly image downloads; a new version applied 31 s after `latest` moved
  (a 2-minute poll, so up to about 2 minutes); `release.ps1` 20 s with
  Flux suspended; `flux resume` back to master 12 s.

**Break it**
- `kubectl edit` something by hand and wait.
- Push a broken manifest. What keeps running?

**Done when** a merge reaches the cluster with nobody connecting to it, and
a rollback is one step you have rehearsed.
- ✅ *(2026-12-23, rehearsal)* The whole path, with a throwaway registry on
  the cluster's network standing in for GHCR and a script for CI's two
  `master` jobs: a cluster built from nothing by `install.ps1` ran the
  published version, 13 Playwright tests passed against it, and a second
  version reached it 31 s after `latest` moved, with nothing run against
  the cluster.
- ✅ *(2026-12-23)* Rollback rehearsed: `tag: latest` → the previous
  version in `source.yaml`, one `kubectl apply -k deploy/k8s/flux`. The old
  version applied after 4 s and served after 8 s. Back to `latest` the same
  way, 7 s.
- ⏳ *Yours:* the real leg. Make `mountain-breath-api` and `-web` public on
  GHCR, merge `dev` into `master`, then make `mountain-breath-manifests`
  public once the first publish has created it. The lab then switches to
  GHCR's images by itself. The pull request also runs `k8s-e2e` for real.
- ⏳ *Yours:* the Break-it answers.

### K10 — Does production move? A decision

**Go only if every line is true:**

- [ ] The laptop has room: at least 2 CPU cores and 2 GB of memory **free
      while the current stack runs**, k3s's documented minimum before any
      workload. *Both yes, with a wide margin: 13 GB of memory available
      of 14 (`free -h`, 2026-12-17) and 12 cores (`nproc`, 2026-12-18). The
      learning cluster idles at 690 MiB (K1). To recheck once the shop's
      own load is measured on it (K4).*
- [ ] K4's zero-loss result, K6's restore drill and K7's alerts all hold.
- [ ] After pulling the power, the cluster comes back by itself.
- [ ] **You can repair it.** Claude breaks the cluster in five ways without
      saying how; you find each one with `kubectl`.

**If no-go**, nothing is wasted. K0, `api migrate`, the shared limiter and
`api cleanup` are already improving the live Compose shop, and the cluster
stays as a lab and a CI check. Write the decision row and close the plan.

**If go**, the cut-over in outline (K10 writes the real runbook):

1. Install k3s *beside* Compose. The ports do not collide: Compose uses only
   loopback ports there. Open the firewall for the cluster's internal
   ranges, and the k3s API to the tailnet only.
2. Use a storage class that **keeps** data when a claim is deleted.
3. Rehearse on a second hostname with its own tunnel, behind a Cloudflare
   login, so search engines never see a duplicate shop (decision #106).
4. Cut over: stop the old API → final backup → restore into the cluster →
   compare row counts → stop the old `cloudflared` → start the new one.
   **Never run both with the same token:** Cloudflare would split visitors
   between two databases.
5. Until the first new order arrives, going back is one step. After it, going
   back means restoring the cluster's data into Compose. Know which side of
   that line you are on.
6. After a quiet week, delete the SSH deploy job and its seven secrets
   (P11).

## 5. How we work through it

- **Each phase:** explain the concepts → write the manifests → apply →
  break it → you explain it back → log entry. Claude writes, you study
  (rule #3), and the *Break it* questions are yours to answer first.
- **Daily coding does not change.** `air`, Vite and the dev Compose file stay
  the fast loop. The cluster is for running the shop, not for editing it.
- **The cluster is disposable.** `k3d cluster delete` is always allowed, and
  rebuilding it from files is the proof that the files are complete.
- **Name the context.** Scripts pass `--context k3d-mountain-breath`
  explicitly, so that one day, with a production context on the same PC, a
  habit cannot hit the wrong cluster.
- **Versions** are pinned when a phase uses them. On 2026-12-17: k3s stable
  v1.37.3, k3d v5.9.0, Gateway API v1.7.0, Flux v2.10.2, Helm v4.3.3. Docker
  Desktop's `kubectl` is v1.36.1, within the one minor version of difference
  that is supported. K9 added SOPS 3.13.3, age 1.4.0 and kubeconform 0.8.0.

## 6. Shelf — after K10, only out of curiosity

- **Write a small controller in Go**: a control loop of our own. The best
  next step for a Go learner.
- CloudNativePG: Postgres with a real replica and failover.
- A second physical machine: the first time Kubernetes would give this shop
  actual availability.
- Argo CD beside Flux, to compare.
- Log aggregation and tracing (BACKLOG §5, "Observability round two").

## Sources

- Ingress NGINX retirement: <https://kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/>; repository archived: <https://github.com/kubernetes/ingress-nginx>
- k3s requirements and firewall rules: <https://docs.k3s.io/installation/requirements>
- k3s memory profile: <https://docs.k3s.io/reference/resource-profiling>
- `preStop` sleep without a shell, which our image does not have: <https://www.kubernetes.dev/resources/keps/3960/>
- Gateway API in Traefik: <https://doc.traefik.io/traefik/reference/install-configuration/providers/kubernetes/kubernetes-gateway/>; configuring the Traefik bundled with k3s: <https://docs.k3s.io/helm>
