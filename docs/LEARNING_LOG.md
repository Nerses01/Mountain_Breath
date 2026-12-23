# Learning Log

A journal of what was learned, session by session. Newest entries on top.

Template for an entry:

```markdown
## YYYY-MM-DD — Phase N: <topic>

**Worked on:** what was built/changed
**Learned:**
- concept 1 — one-line takeaway
- concept 2 — one-line takeaway
**Questions / to revisit:**
- open question
```

---

## 2026-12-23 — K9: the cluster deploys itself (decisions #127, #128)

**Worked on:** three CI jobs: `manifests` validates on every push what Flux
would apply; `k8s-e2e` runs the 13 Playwright tests in a k3d cluster on
pull requests; `manifests-publish` pushes each green `master` commit's
manifests to GHCR as an OCI artifact. Flux in the lab follows that
artifact, and `install.ps1` turns a new cluster into a Flux-run one. The
Secrets are encrypted in Git with SOPS and a post-quantum age key.
kube-state-metrics became a HelmRelease. Rehearsed with a throwaway
registry instead of GHCR: from nothing to a released shop in 319 s, a new
version applied 31 s after it was published with nothing run against the
cluster, and a rollback that served after 8 s. Rehearsing the CI job found
a real race: a new k3s serves the Gateway kinds about 47 s after it starts.

**Learned:**
- *Push vs pull is about who holds the credentials.* A push deploy needs a
  way into the target (the SSH job's VPN, key and timeouts). In a pull
  deploy the target holds a read-only view of a registry and asks. The
  cluster then needs no inbound door at all, as with the Cloudflare tunnel.
- *GitOps is a control loop over files.* `kubectl apply` happens once;
  Flux's Kustomization re-applies every 5 minutes and undoes what differs.
  It is a Deployment's loop one level up: there the desired state is a
  replica count, here it is a folder.
- *An OCI artifact is just a tarball with an address,* the same format as an
  image. Publishing the manifests beside the images, under the same SHA,
  makes "which code runs with which config" a single fact. Pinning
  rollback to a tag is then one edit.
- *`prune` is `rm` for everything the new version drops.* It is right for
  a forgotten Deployment and catastrophic for a volume. So: annotations on
  what must survive, and `deletionPolicy: Orphan`, because by default
  deleting the Kustomization deletes everything it ever applied.
- *Server-side vs client-side apply.* Flux applies server-side: the API
  server records which manager owns each field. `kubectl apply` keeps a
  note of the last file in an annotation and compares against that. Mixing
  them works, with a warning the first time.
- *SOPS encrypts values, not files.* The keys, names and labels stay
  readable, so a review still sees which Secret changed. The data key is
  wrapped once per recipient: here one age key, held by this PC and by the
  cluster.
- *A post-quantum key is a bet about the future reader:* these files stay
  in a public history forever, and harvest-now-decrypt-later is the threat
  ML-KEM answers. A default worth keeping, after testing that every tool in
  the chain reads it.
- *Pipes hide failures unless told otherwise.* A shell pipe's status is its
  last command's. kubeconform validates empty input happily, so a failed
  `flux build` would have passed. GitHub adds `pipefail` only when the job
  names `shell: bash`. It is the shell's version of an ignored return
  value.

**Questions / to revisit:**
- How would I notice a failed reconciliation without looking? (BACKLOG:
  Flux to Telegram.)
- Who manages the manager? Flux's two objects are applied by hand; one root
  object could hand even those to the artifact.

---

## 2026-12-22 — K8: lock it down, and a modern front door (decisions #125, #126)

**Worked on:** NetworkPolicies that deny everything and allow each real
arrow once; the `restricted` Pod Security Standard on the namespace, which
meant giving four root images a user (nginx 101, still on port 80); the
shop served through a Gateway and an HTTPRoute by the Traefik that k3s
ships; five security headers in nginx. Measured first: a stray Pod reached
Postgres and read two `/metrics` pages. After: refused before it starts,
and with a compliant security context it gets nothing but DNS. The policies
found a bug: a new Pod is refused for its first half second, so the
nightly Jobs failed every time. `migrate`, `cleanup` and the backup now
wait up to 15 s.

**Learned:**
- *A NetworkPolicy is an allow-list that starts empty only once
  something selects the Pod.* With no policy everything is allowed; the
  first policy that selects a Pod for a direction refuses everything else
  in that direction. Policies only add, never subtract. And the API server
  only stores them: a controller in the network, here kube-router, does
  the refusing. A cluster without one accepts the objects and enforces
  nothing.
- *Allow at the receiver.* Each destination lists its senders, so "who can
  reach Postgres" is one object to read. Egress rules then only decide what
  may leave the namespace.
- *Enforcement is asynchronous.* The Pod starts, and its address joins the
  allow lists a moment later. Kubernetes' documentation says so: wait for
  what you need. A Job that fails at once and retries in a new Pod meets
  the same moment every time, like a retry loop that re-creates the
  condition it retries.
- *Pod Security is a check at the door, not a sandbox.* Admission reads the
  Pod's spec and refuses it with every violation named. The settings
  themselves (`no_new_privs`, no capabilities, seccomp, a numeric non-root
  user) are kernel features: what a C++ program would get from `setuid`,
  `prctl` and a seccomp filter, written as data.
- *"Not root" must be a number.* The kubelet checks `runAsNonRoot` against
  a uid. An image that says `USER nginx` cannot be checked, so the
  Dockerfile says `USER 101`.
- *Gateway API splits the door from the routes.* The Gateway is the
  environment's: port, hostnames, later a certificate. The HTTPRoute is the
  application's: this path to that Service. Ingress kept both in one
  object, which is why one team could not own one half.
- *nginx's `add_header` replaces, it does not merge.* A location with one
  header of its own silently drops every header from the server block.
  `add_header_inherit merge` (1.29.3) fixes it; without it `/assets/` lost
  all five, tried.

**Questions / to revisit:**
- HSTS and a script/style CSP for the live site: your decision (BACKLOG
  §5).
- K10: through Traefik, Cloudflare's `CF-Connecting-IP` still reaches
  nginx unchanged, so the per-visitor count survives a move. Worth
  testing with a real tunnel.

---

## 2026-12-22 — K7: monitoring that understands Pods (decision #124)

**Worked on:** Prometheus, Alertmanager and Grafana in the cluster, from the
same rule, template and dashboard files Compose uses. Prometheus finds the
API's Pods by asking the Kubernetes API. kube-state-metrics, installed with
Helm, adds the cluster's own facts: restarts, failed Jobs. Measured first:
with the API scaled to zero, the shop answered 502 and `APIDown` said
`inactive`. Then all eight alerts fired on purpose.

**Learned:**
- *"Down" and "not there" are different answers.* `up == 0` asks about
  targets that exist; a deleted Pod is no target, so the question had
  nothing to be 0 and the rule stayed green over a dead shop. `absent()`
  asks whether anything answered at all. A dashboard needs the same care:
  `sum(up)` over nothing is "No data", `or vector(0)` makes it a red 0.
- *A program's permissions are a list, and the default list is long.*
  RBAC is an allow-list per identity: Prometheus may list and watch Pods,
  in one namespace, and nothing else. The chart's defaults would have let
  kube-state-metrics read every Secret, because listing a Secret returns
  its contents.
- *Hashed names connect a file to the Pods that read it.* A changed rule is
  a new ConfigMap name, a changed Pod template, a rollout. Compose has no
  such link, which is why production still runs the old rule until someone
  restarts Prometheus.
- *A missing secret should stop its user, and only its user.* Kubernetes
  held Alertmanager in ContainerCreating with the reason, and started that
  same Pod once the Secret existed. Making the Secret in Kustomize would
  have failed the whole `apply` instead.
- *Helm is a package manager for manifests.* A chart is a template folder,
  values fill it in, and a release is one installed copy with a history.
  `helm upgrade --install` with a pinned version is the idempotent form,
  like `apply`.
- *Check where a request is going before sending it.* A port-forward that
  could not bind exited quietly, and my test requests went through an SSH
  tunnel to production's Grafana. All were refused, but a check now sends
  nothing until the forward says it is listening.

**Questions / to revisit:**
- Who alerts when Prometheus itself stops? (BACKLOG: a Watchdog to an
  outside heartbeat.)
- K8: NetworkPolicies, so only Prometheus can reach the `/metrics` ports.

---

## 2026-12-22 — K6: scheduled work and backups (decision #123)

**Worked on:** a new verb, `api cleanup`, deletes expired sessions and
spent reset links and exits. A CronJob runs it nightly in the cluster, and
a systemd timer runs it on the laptop. A second CronJob dumps Postgres and
archives the uploads onto a disk of its own, then restores the dump into a
scratch database and compares counts with the live one. The first run was
correct: 6 products, 264 orders, 10 users and schema 29 on both sides.

**Learned:**
- *A timer inside the server runs once per copy of the server.* With two
  Pods, an in-process ticker would clean up twice. Scheduled work belongs
  outside the replicas: a verb of the same binary, started by a scheduler
  that exists exactly once. (Payments' planned ticker changes to match.)
- *A scheduled job will run twice one day.* A missed start is retried, a
  slow run can overlap the next one, and a Job retries a failed Pod. So the job
  must be safe to repeat: a `DELETE … WHERE expired` run twice deletes
  nothing the second time. `concurrencyPolicy: Forbid` keeps two runs from
  overlapping; it does not make a single run safe to repeat.
- *A backup you have not restored is a hope.* The drill runs after every
  backup, as the container that starts only when the backup succeeded, and
  its failure fails the Job.
- *Init containers are sequence; containers are parallel.* Backup then
  drill is an order, so the backup is the init container.
- *The cluster's clock is UTC.* `timeZone: Asia/Yerevan` keeps "03:30"
  meaning the shop's night, and the API server refuses a zone it does not
  know (`Mars/Olympus_Mons` was rejected by a server-side dry run).
- *`apply` reports what it sent, not what changed.* "configured" came back
  for files that had not changed; `kubectl diff` is the question to ask.

**Questions / to revisit:**
- K7: a failed backup is silent until something watches the Job's status.
- The lab's backups sit in the same cluster as the data. The off-machine
  copy is production's: `rclone` to Cloudflare R2 (#103), not repeated here.

---

## 2026-12-22 — K5: two replicas that behave as one (decision #122)

**Worked on:** the login limiter moved from each process's memory to
Postgres (migration 29), the API runs as 2 to 4 Pods under an autoscaler, web
as 2, each with a disruption budget, and the lab cluster has a second node.
Measured first: with two Pods, 20 wrong passwords for one account went
through, 10 to each Pod. After: the 11th is refused, whichever Pod answers.

**Learned:**
- *A mutex protects threads, not processes.* Two Pods are two address
  spaces. State that must be shared goes where both can see it, and the
  operation must be one step there: `INSERT … ON CONFLICT DO UPDATE …
  RETURNING` is `fetch_add` for a row. Read-then-write gave fifty
  simultaneous callers a highest count of 2.
- *The database's clock is the one clock.* With `now()` in the statement,
  two Pods cannot disagree about when a window started.
- *Who the visitor is depends on the path.* The cluster rewrote my address
  to the node's, differently on each node, so one visitor became two. A
  limiter keyed by address is only as good as the address it is given.
- *An autoscaler and a fixed `replicas` fight.* Whoever wrote last wins, so
  the number belongs to one of them only.
- *A disk belongs to a node.* The scheduler picked a node once, for each
  disk's first Pod; from then on the Pods follow their disks. Both API Pods
  sit where the uploads disk is, and Postgres where its data is.

**Questions / to revisit:**
- K8: a front door that passes on the visitor's address, so the limiter
  sees the visitor and not the node.

---

## 2026-12-22 — The deploy after PR #11 failed at login (decision #121)

**Worked on:** PR #11 merged, every check green, and the deploy job stopped at
`docker login ghcr.io` with `denied`. The personal token in `GH_PAT` had
expired. The shop never noticed: the script stops at the first error
(`set -e`), so nothing was pulled and the September containers kept serving.
The deploy job now logs in with its own `GITHUB_TOKEN` and logs out at the end.

**Learned:**
- *A credential that is used rarely fails late.* Set on 2 September, last used
  7 September, expired in between, and found three months later by the one
  deploy that mattered. A token made for each run can't do that.
- *Every job has a token of its own.* GitHub issues it for one run with the
  `permissions:` the job names, and it dies with the job. Naming permissions
  sets every scope not named to none.
- *`trap … EXIT` is a scope guard.* The shell runs it however the script ends,
  including the early exit `set -e` makes on a failure. Like a C++ destructor,
  it runs when control leaves, for any reason.
- *Copying files is part of the release.* The copy step runs before the login,
  so the server got the new Compose file without the new images. That is safe
  only while nobody runs `up` there by hand.

**Questions / to revisit:**
- The copy step and the pull are two halves of one release that can come
  apart. Should the copy go to a new folder and become the live one only after
  `up` succeeds?

---

## 2026-12-21 — K4: releases with no lost requests (decisions #119, #120)

**Worked on:** probes, the stopping sequence, memory limits, and
[release.ps1](../deploy/k8s/release.ps1), which tags every release with its
commit. A release of API and nginx together lost 51 requests before and 0 in
four releases after. A frozen API is replaced in 38 s; under Compose it never
was. Measuring memory before choosing limits found a real bug in the uploads.

**Learned:**
- *Ready, alive, started: three questions.* A failed readiness probe takes a
  Pod out of the Service; a failed liveness probe restarts it. Asking about
  the database in the second one would turn one outage into two.
- *Stopping is a race.* SIGTERM and "this address is gone" are sent at the same
  moment and arrive at different speeds. Waiting 5 s before the signal is the
  whole fix.
- *Memory limits kill, CPU limits slow down.* Memory that is in use cannot be
  taken back, so the only way to enforce a limit is SIGKILL (exit code 137 =
  128 + 9). Unlike `std::bad_alloc`, the program is never told.
- *Measure, then limit.* The API idles at 9 MB, so 128 Mi looked generous. A
  few videos at once needed five times that.
- *Clean-up tied to one object misses its copies.* Go deletes an upload's
  temporary file through the original request; the middleware had passed on a
  copy. In C++ terms: the destructor ran on the wrong object.
- *Check what a passing test really covered.* The first run with slow requests
  lost none, but they had all finished before SIGTERM came. The log showed it.

**Questions / to revisit:**
- The Break-it questions in PLAN_KUBERNETES K4, answered before running them.
- With two API Pods, whose memory is the login limiter in? K5.

---

## 2026-12-21 — K3: the whole shop from one command (decisions #117, #118)

**Worked on:** first the deploy job, which now runs the migration on its own
before Compose replaces anything. Then K3: `kubectl apply -k` turns an empty
cluster into a working shop in 115 s. The nginx config became a template,
uploads got a disk, mail lands in Mailpit, and Playwright can test any running
site. All 13 tests pass against the cluster.

**Learned:**
- *Replacing and starting are separate steps.* Compose removes the old
  containers first and only then honours `depends_on`. A check that must be
  able to say "stop" has to run before `up`, not inside it.
- *Configuration belongs to the place, not the image.* The same web image runs
  on two networks because the DNS server and the API's name are read at start.
- *A program in a Pod finds "api" by trying suffixes.* `/etc/resolv.conf` lists
  them, and the C library tries each. nginx has its own resolver, which does
  not, so it needs the full name.
- *A name that contains a hash of the content turns an edit into a rollout.*
  Like a content-addressed file name in Vite's `/assets/`: new content, new
  name, and everything that refers to it has to follow.
- *That same trick breaks whatever cannot change.* A Job's template is
  immutable, so it must not refer to a name that moves.
- *Test the test.* My first photo check compared two identical hashes. Both
  were the hash of an empty string, because the upload had been refused.

**Questions / to revisit:**
- The Break-it questions in PLAN_KUBERNETES K3, answered before running them.
- A Pod is ready 341 ms before it answers: K4.

---

## 2026-12-18 — K2: Postgres, migrations and secrets in the cluster (decision #116)

**Worked on:** the catalogue now answers from inside the cluster. Postgres is a
StatefulSet with a 1 GiB volume, the API migrates the database in an init
container before it starts, and a local-only Job loads the seed data. The SQL
files moved into the api binary (`api migrate`), which Compose and CI now use
too. From an empty machine to a seeded shop: 133 s.

**Learned:**
- *A StatefulSet keeps a name and its claim, not a Pod.* Deleting `postgres-0`
  gave a new Pod with a new address, the same name and the same volume. The
  catalogue failed for about 5 s and the API never restarted: its connection
  pool reconnected.
- *Nothing waits for anything.* There is no `depends_on`. The API's init
  container fails until Postgres answers, and the kubelet retries with growing
  pauses. A few `CrashLoopBackOff`s at first start are the design. The price
  was 42 s of waiting in the 133.
- *`//go:embed` makes the schema part of the program*, like C++23's
  `#embed`. One image holds the code and the schema it needs, so a deploy
  cannot pair the wrong two.
- *A rollback must survive a newer database, and a dirty one.* The usual
  reason to roll back is a migration that failed. The stock tool refuses both
  cases, and would have blocked the rollback itself.
- *A Secret is encoded, not encrypted.* `base64 -d` prints the password.
  What protects it is who may read it, and that it is not in Git.
- *Kustomize is a base class with overrides.* The base describes the shop; the
  overlay adds what only this machine has: the password file and the seed Job.
- *A mistake to remember:* `k3d image import` exits 0 when it fails, and my
  script had hidden its output. A tool's exit code is a claim, not a proof.

**Questions / to revisit:**
- The Break-it questions in PLAN_KUBERNETES K2, answered before running them.
- Postgres runs as root in its Pod until it drops to its own user: K8.

---

## 2026-12-18 — K1: a cluster, and one Pod (decision #115)

**Worked on:** k3d v5.9.0 installed; [deploy/k8s/k3d.yaml](../deploy/k8s/k3d.yaml)
creates a one-node k3s v1.37.3 cluster. `web` ran first by command, then
from [deploy/k8s/base/](../deploy/k8s/base/). The storefront loads at
http://localhost:8088 and its API calls fail with 502, as planned until K3.
Deleting the cluster and rebuilding it from the files took 27 s; idle, it
uses 690 MiB.

**Learned:**
- *Apply stores a wish; controllers grant it.* `kubectl events` shows the
  chain in order: Deployment scaled a ReplicaSet 0 → 1, the ReplicaSet
  created a Pod, the scheduler placed it, the kubelet started it. Nobody
  called "start nginx".
- *A Service holds a query, not a list.* Its selector is re-run as Pods come
  and go, and the answer is kept in an EndpointSlice. `describe service`
  shows both, which is how a selector typo is found: endpoints `<none>`.
- *The node is a separate machine, with its own image store.* A Docker image
  is invisible to the cluster until `k3d image import` copies it into the
  node's containerd. A name with no registry means Docker Hub.
- *Defaults worth overriding:* k3d publishes the Kubernetes API on every
  network interface, and follows its own k3s version. Both are fixed in
  the file, so they cannot drift.
- *A mistake to remember:* `docker logout ghcr.io`, run to test anonymous
  access, deletes a saved login. Testing access needs a separate Docker
  config (`DOCKER_CONFIG`), never the real one.

**Questions / to revisit:**
- The Break-it questions in PLAN_KUBERNETES K1, answered before running
  them.
- nginx sees every visitor as `10.42.0.1` (NodePort source NAT): what
  K10 must do so the login limiter still sees real addresses.

---

## 2026-12-18 — A stranger could spend the shop's mail (decision #114)

**Worked on:** the backlog item found during K0. Resend sends 100 mails a
day and then refuses everything, order confirmations included; the footer
form mailed any address typed into it. Newsletter confirmations and
password resets now get 20 each in any 24 hours, counted in a new
`mail_sends` table; order mail is not counted and keeps the rest. The
footer and the settings switch now say why a sign-up was refused, in the
reader's language: before, the footer showed nothing at all for a 429.

**Learned:**
- *A limit on a shared resource needs a shared counter.* The quota belongs
  to the Resend account, not to one process, so memory was the wrong home:
  every deploy would forget it, and two replicas would each count to 100.
- *Count-then-insert is a race even inside a transaction.* Under READ
  COMMITTED, two transactions both read 19 and both insert. Measured: with
  the lock removed, 10 of 10 concurrent sends got through a limit of 3.
  `LOCK TABLE … IN SHARE ROW EXCLUSIVE MODE` is the mutex, and COMMIT
  releases it, as a `std::lock_guard` does at the end of its scope.
- *Where a check sits can leak more than what it says.* The newsletter
  must ask before it looks at the address (otherwise only non-subscribers
  get refused, and the refusal tells who is on the list). The reset must
  ask after (otherwise invented addresses spend the real customers'
  share), and must refuse with the usual 204. Two mutation tests pin each
  placement.
- *Windows quirk:* Vitest started from Git Bash sees `c:/…` with a
  lower-case drive letter, loads itself twice and fails with "failed to
  find the current suite". Run it from PowerShell, or any shell whose
  working directory starts with `C:\`.

**Questions / to revisit:**
- Registration still has no limit (BACKLOG §5). Each fake account could
  also place orders, which take stock, not only mail.

---

## 2026-12-17 — K0's code is done: budgets, probes, and the price of a clean stop (decisions #112, #113)

**Worked on:** the last four items of PLAN_KUBERNETES K0. A second limiter
budget per address; `/livez` and `/readyz`; `MB_DB_MAX_CONNS`;
`load/deploy-gap.js`. The two probes were tried against a Postgres frozen
with `docker pause`: liveness stayed 200, readiness said 503 after a second
and recovered by itself, and the API was never restarted.

**Corrected from the session below:** the SIGTERM fix was reported as pure
gain. It has a cost that had not been measured. With a 5-second request in
progress, a deploy now keeps everybody else out for 4.7 s (218 failed
requests) instead of 0.5 s. The old number was low because the old code
threw the slow request away. Kept on purpose, reasons in #113.

**Learned:**
- *Liveness and readiness differ in the reaction, not in the check.* One
  failure means "kill it", the other "send nobody here for now". Ask of
  every check: would killing the process repair this? For a database, no.
- *A frozen dependency is worse than a dead one.* A dead server refuses at
  once, a frozen one never answers, so every question to another machine
  needs a deadline. `context.WithTimeout` carries it down to the socket;
  in C++ it would be a `stop_token` passed through every call.
- *To measure an outage, send at a constant rate.* Virtual users that wait
  for their answer stop asking during the outage, so the worse it is, the
  less of it they see. The name for this is coordinated omission.
- *A default taken from the hardware is a hidden input.* Four connections
  on one machine and twelve on another, from the same image.
- *The order of two checks can be a security property.* Both orders answer
  429. Only one of them stops the attacker from filling our memory.
- *`testing/synctest` gives a test its own clock.* "Gives up after exactly
  one second" is checked in no time at all; the limiter's hand-made `now`
  field solves the same problem the older way.

**Questions / to revisit:**
- The deploy gap on the laptop: runbook, "Measure the deploy gap".
- Two new backlog lines in §5: newsletter mail can use up the daily quota,
  and registration has no limit.
- nginx answers `/readyz` with 200 and the storefront page. Nothing uses it
  from outside today; remember it on the day an uptime monitor is added.

## 2026-12-17 — K0 begins: the two bugs (decision #111)

**Worked on:** both bugs from the planning session below.
(1) `shutdownSignals` now includes SIGTERM, and `serve` was split out of
`run` so that a test can drive a shutdown without a database. Compose
waits 15 s before killing, longer than the api's own 10 s.
(2) `clientAddr` decides who the visitor is: `X-Real-IP`, but only from
our own proxies. nginx learned to read `CF-Connecting-IP`, and the parked
Caddyfile got the matching lines, because it sends `/api` past nginx.
Proven three ways: tests, the same tests failing with each bug put back,
and the real Compose file replaying the original scenario.

**Learned:**
- *An unregistered signal is not ignored, it is fatal.* The default action
  of SIGTERM is to end the process. The regression test sends a real one
  to its own process, so with the bug back the test does not "fail": the
  test binary is killed.
- *A header is a claim; a TCP peer is a fact.* The fact names the wrong
  party (the proxy) and the claim can be a lie. Believing the claim only
  from a peer we know combines them.
- *There are two opposite bugs here, and one test each.* Trust nobody and
  the owner is locked out; trust everybody and there is no limit. A test
  suite with only the first would have accepted the second as the fix.
- *"One address" is an IPv4 idea.* An IPv6 home gets a /64, 2^64
  addresses, so the limiter counts networks there.
- *Two timeouts that guard each other must differ.* Docker's default wait
  equalled our own grace period, so the kill could have landed at the very
  moment we were finishing. Same rule later for Kubernetes' 30 s.

**Questions / to revisit:**
- After the next `master` deploy, look at nginx's log on the laptop: the
  first column should show visitors, not `172.…`. That deploy itself still
  stops the OLD binary the old way; the one after it is the first clean
  one.
- Memory on the laptop: 13 GB available. K10 will not be decided by that.

## 2026-12-17 — Planning Kubernetes, and two live bugs found on the way

**Worked on:** [PLAN_KUBERNETES.md](PLAN_KUBERNETES.md), eleven phases
from "fix the app first" to "does production move?". Planned from
measurements rather than from the feature list: the API, nginx and
Postgres ran in throwaway containers, and each suspected problem was
reproduced before it earned a line. No application code changed.

**Learned:**
- *Graceful shutdown was written in Phase 1 for Ctrl+C, and has never run
  in production.* Ctrl+C is SIGINT; Docker, systemd and Kubernetes send
  SIGTERM. Same handler idea as C++'s `sigaction`, where you also have to
  name each signal you want.
- *Behind a proxy, the peer address is the proxy's.* The login limiter
  keys on it, so all visitors share one "IP", and one stranger can use up
  a customer's attempts. The unit test passes because it checks the
  counting, not where the address comes from.
- *`restart:` watches for exits, not for health.* A frozen API was marked
  `unhealthy` and left alone. Detecting and reacting are two features,
  and Compose has only the first.
- *Measure the problem before buying the solution.* The gap during a
  Compose deploy, the textbook reason for Kubernetes, turned out to be
  0.1–0.4 s on the dev PC. Real, and much smaller than the two bugs that
  Kubernetes would not have fixed.
- *A proxy can hide a limit.* nginx collects a slow request body before
  passing it on, so the API's 5 s `ReadTimeout` never fires. Without
  nginx, an 8 s body gets a `400`.

**Questions / to revisit:**
- The measured gap is the dev PC's; K0 repeats it on the laptop.

## 2026-09-28 — The repository as a portfolio surface: README, About box, topics

**Worked on:** the README still said Phase 9 was "waiting on hosting",
26 days after the shop went live. Rewritten as the landing page a
recruiter or reviewer meets first: brand icon, live badges, links to the
three language roots and the live API, screenshots of the real site, the
feature set by area, the engineering highlights a reviewer would open
first, a Mermaid diagram of the production shape (edge → tunnel → nginx
→ API → Postgres, with CD, mail, alerts and backups drawn where they
attach), the test layers, the full documentation table, and the road
from July to the launch. The GitHub **About** box — description, website
link, topics — set with `gh repo edit`. Then, at the developer's
direction, every mention of the learning project came out of the README
and the About text: the repository's front page presents the shop; the
learning framework stays in `docs/` (RULES.md, this log), one click away
rather than on the door. Screenshots captured by a
throwaway Playwright script against the live site (viewport 1440×900,
`networkidle` + `document.fonts.ready`, product URL taken from the
sitemap rather than guessed), committed under `docs/images/`.

**Learned:**
- *The About box is repository metadata, not a file* — description,
  homepage and topics live on the GitHub side (`PATCH /repos/{o}/{r}`
  and `PUT …/topics` under the hood), so no commit carries them; `gh
  repo edit` is the scriptable way and `gh repo view --json` reads them
  back. Topics are the discoverability index (`github.com/topics/<x>`),
  lowercase-hyphenated, twenty at most.
- *A README is rendered through a whitelist* — GitHub keeps a safe HTML
  subset (`<p align>`, `<table>`, `<img width>`, `<details>`, `<sub>`)
  and strips styles and scripts, so layout is done with that subset;
  Mermaid fences render natively, so the architecture diagram is text
  in the diff rather than a PNG that rots.
- *Badges can state facts instead of claims* — shields.io's `website`
  endpoint probes the URL when the page renders and the
  `github/actions/workflow/status` one reads the Actions API, so "live"
  and "CI passing" are measured on view, not typed once. Static badges
  (Go 1.26, React 19) are the ones that will drift; the stack table
  beside them is where they get corrected.
- *Relative image paths resolve to raw blobs* — `docs/images/x.png` in
  the README works on GitHub without a raw URL. The cost is that binary
  assets are permanent history: every re-shoot adds its megabytes
  forever, so keep the set small (three files, ~620 KB) and re-shoot only
  when the site genuinely changes.
- *The screenshot script is the e2e toolchain reused* — Playwright's
  Chromium was already installed for the purchase journey; a real
  browser at a fixed viewport is the only honest way to capture what a
  visitor sees, and reading the product URL from `sitemap.xml` uses the
  site's own contract instead of guessing a route.
- *Honesty is the asset* — the shop tiles are designed placeholders
  until the photography lands, and the caption says so. A README that a
  reader can catch contradicting the repo one click away is worth less
  than one that does not.
- *A front page has one job* — the first draft framed the repository as
  a learning project, because that is how the work is organised
  internally; the developer's call was that the page should present the
  product, and the process should stay in the docs that hold it. The
  same split as a shipped library's README versus its CONTRIBUTING
  file: what it is first, and separately, how it is made.

**Questions / to revisit:**
- Re-shoot `docs/images/` when BACKLOG §2's photography ships; the
  product and shop captures show placeholder tiles by design.
- An Armenian home capture was taken and dropped before committing: the
  Armenian and Russian translations are due a refactor (§2's native
  review), and a screenshot freezes today's wording into history. Add a
  `/hy` capture back once that copy is final.
- GitHub's **social preview** (the card Slack and Twitter unfurl) is
  UI-only — no API, no `gh` flag — and belongs with the `og:image` item
  in BACKLOG §5; the home capture is a usable stand-in until the brand
  card exists.
- The static version badges will lag upgrades; the CI badge and the
  website badge never will. Consider dropping the version numbers from
  the badges if they prove annoying to keep true.

---

## 2026-09-07 — Cash and bank transfer as complete flows; dram becomes the default (decision #110)

**Worked on:** "implement cash" turned out to be three gaps, found by
mapping what cash on delivery already was. (1) The first-visit currency
was USD, and cash is AMD-only by the design's rule, so a new visitor saw
the Cash option greyed out — "not implemented" to anyone looking. Both
defaults flip to dram: `domain.DefaultCurrency` and the frontend's
`DEFAULT_CURRENCY`, the rule untouched. (2) After checkout nothing said
HOW to pay, for either method. The API now composes
`payment_instructions` on the customer's own order reads while unpaid —
amount and currency; for a transfer the purpose line `MB-<id>`
(`domain.TransferReference`) and the family's account from `MB_BANK_*`
(`domain.BankDetails`, zero value = "details follow by email") — and the
confirmation mail's new paragraph is built from the same pieces, in three
languages. A `PaymentInstructions` panel renders it on the order page.
(3) A cash order marked delivered stayed "payment pending" until a second
admin click. `domain.PaymentSettlesOnDelivery(cash)` now flips
`payment_status` inside `applyOrderStatusTx`, which takes the locked row
by pointer and updates it as it writes. Tests at every layer: domain
rules, the handler (instructions present/absent per method and status,
the mail's text), the mail builder, the store's delivery transaction
(cash settles, a transfer never does), the panel. The Postman checkout
script asserts the instructions.

**The fallout of a default:** sixteen tests across both sides had
encoded "dollars unless said otherwise" without saying so. Request-URL
tests now expect dram; component tests whose fixtures are dollar reads
render inside a dollar market (`CurrencyProvider` + a stored choice) and
say why; handler tests whose figures are dollar figures ask for dollars
in the URL. One new test pins the point: cash is offered in the default
market.

**Found, on the laptop, first real order:** the checkout mail said "we
will email you the account details" although `deploy/.env` held the
three `MB_BANK_*` lines — `docker inspect` showed the api container had
none of them. Compose feeds `.env` to the compose FILE's `${…}`, never
to a container's process: a service receives exactly what its
`environment:` block lists, and I had added the variables to the code
and the examples but not to that block. Three pass-through lines in
both compose files; a deploy carries them. The fallback sentence did
its job — it said the truth instead of printing blanks — and the
`inspect` command was the diagnosis in one line.

**Learned:**
- *A greyed-out option reads as a missing feature* — the rule was right
  (a courier collects dram), the DEFAULT was wrong: it put every new
  visitor in the one market where the rule bites. Defaults are product
  decisions dressed as constants.
- *Compose once, render twice* — the page and the mail must tell one
  story about money, so the instructions are composed server-side from
  domain functions and both consumers read the same output. The same
  reasoning as F2's data export reusing the screens' reads.
- *Deployment data is env, not source* — the family's account number is like
  `MB_MAIL_FROM`: real, not secret, and different per deployment. And an
  unset value gets an honest fallback sentence, never blank fields.
- *A settlement rule belongs in the transaction that makes it true* —
  cash is paid the moment it is delivered, so the money fact and the
  parcel fact commit together, guarded by the current status. The
  pointer-taking `applyOrderStatusTx` returns what the database now
  holds without a second read — Go's `*T` doing what a C++ reference
  parameter would.
- *"Default" is a contract with a name* — tests that spelled the
  fallback as `USD` broke; tests that spelled it `domain.DefaultCurrency`
  did not. Assert the contract, not its current value.
- *A fixture carries its market* — a `currency: 'USD'` fixture rendered
  in a dram context is a lie the test tells itself; wrapping the render
  in the market the fixture came from makes the assumption visible.

**Questions / to revisit:**
- The field was born as "IBAN" and renamed to "account" the same day:
  Armenia is not in the IBAN registry, and the family's Ameriabank
  account is a plain local number. Naming a field after one country's
  format is a small lie that a form label repeats to every customer.
  A foreign customer paying in USD would still need SWIFT/BIC; add
  `MB_BANK_SWIFT` when the first one asks.
- The status mails (confirmed/shipped) do not repeat the account for an
  unpaid transfer; if the family finds customers losing the first mail,
  the confirmed mail can carry the same paragraph.
- Operator step: `MB_BANK_*` into `deploy/.env` on the laptop, then
  `up -d api` (BACKLOG §3).

---

## 2026-09-07 — §3 frozen, so the checkout stops offering what it cannot take (decision #109)

**Worked on:** the one line #107 left open — the checkout still
preselected `card`. The domain now has two lists: `PaymentMethods`
(every value an order may carry, the CHECK constraint spelled in Go) and
`OfferedPaymentMethods` (what a new order may choose: transfer and cash);
`ValidatePayment` checks the second, so a hand-made request with `card`
is a 400 like any unknown method. The page drops the third payment card
and the decorative card-number stubs, preselects bank transfer, and the
six locale keys the stub owned go with it in all three languages. A
handler test pins the refusal; the checkout fixtures and the Postman 400
example move to bank transfer. Historic card orders render everywhere
they did.

**Learned:**
- *Valid-to-store and valid-to-choose are different sets* — one list
  would have forced a choice between rejecting historic rows and offering
  a method nobody can collect on. Two lists, the DB constraint untouched:
  the vocabulary keeps the word, the menu drops it. The C++ shape: the
  enum keeps its enumerator; a whitelist decides what is selectable.
- *Refuse in the API, not just the UI* — hiding a button is not a rule;
  a request built by hand still reaches the handler. The domain check is
  the rule, the page merely agrees with it.
- *Thaw cost is a design property* — one list entry and one JSX block.
  Freezing a feature should be as cheap to undo as it was to do.
- *A canvas departure gets its sentence* — the mock draws three payment
  cards; rule #16 wants the reason where the departure happens, and #107
  is the reason.

**Questions / to revisit:**
- `order:method.card` and `PayCard` stay for history; the dead-i18n sweep
  in §5 must not remove them.
- Should the admin's order list filter by method now that two are live?
  Nothing has asked for it yet.

---

## 2026-09-07 — Detour: the site icon (decision #108)

**Worked on:** the browser tab and Google's result rows still showed
Vite's template bolt. Replaced it with the brand mark — honey square,
Poppins ExtraBold "M" — as a generated icon set: `icon.svg`, a
16/32/48 px `favicon.ico`, a full-bleed `apple-touch-icon.png`,
192/512 PNGs behind a `manifest.webmanifest`, and `theme-color`. One
source of truth (`frontend/scripts/icons.ts`), one generator that
rasterises through Playwright's Chromium, and a Vitest contract that
pins the committed files to the generator, to `index.html` and to the
colour tokens. The two Vite template files are gone.
**Learned:**
- an icon file renders in an isolated context that loads nothing — no
  webfont — so the letter has to be an outline. Measured the real
  glyph by drawing it on a canvas at 1000 px and scanning pixel rows:
  13 corners, a flat foot at the baseline, the notch at 64% of cap
  height. The browser as a measuring instrument
- `.ico` is a 6-byte header, 16-byte directory entries, then whole
  PNGs (allowed since Vista); PNG keeps width/height at bytes 16 and
  20, big-endian. `DataView` is the disciplined `reinterpret_cast`:
  the endianness is an argument on every read, not a property of the
  CPU the code happens to run on
- Node 24 runs TypeScript directly by stripping types; the tsconfig's
  `erasableSyntaxOnly` is the same contract seen from the other side
- the browser rules that shaped `index.html`: ICO first with
  `sizes="32x32"`, SVG second (Chrome/Firefox take the SVG, Safari
  cannot and takes the ICO); iOS composites transparency over black,
  so its icon is full bleed; nginx types by extension and this image's
  table has no `.webmanifest`
- favicons are cached harder than anything else a site serves: a
  changed icon wants a new URL, and Google shows the new one only
  after it re-crawls the home page — Search Console's "request
  indexing" hurries it
- two tooling traps: Node resolves a script's imports from the
  script's own directory, not the cwd (a scratch script outside
  `frontend/` cannot import Playwright); and under Vitest's jsdom
  environment `import.meta.url` is an `http://` URL, so file paths in
  tests hang off `process.cwd()`
**Questions / to revisit:**
- `og:image` and an `Organization` JSON-LD with `logo` — the two other
  surfaces a brand image shows on (link previews, the knowledge
  panel); backlog §5

---

## 2026-09-07 — Backlog §3: the paperwork, and a freeze

**Worked on:** no code. The legal half of P0 — what an Armenian seller
must do before a bank will sign an acquiring contract — researched
from Armenian sources and written up as
[PAPERWORK_ARMENIA.md](PAPERWORK_ARMENIA.md): individual entrepreneur
vs LLC, the 12 steps with costs and days, the tax regimes (turnover tax
at 7% for own production; the 0% micro regime probably closed to
e-commerce since 2025), the recurring calendar, and the four code items
the bank's terms and the July-2026 consumer law create. Then the
question "can we skip all of it and sell as a natural person?" — yes
for selling own honey, no for card payments — and the decision to
**freeze §3**: the shop stays on bank transfer + cash until the family
decides whether to register an IE (decision #107).
**Learned:**
- a payment integration's first dependency is a merchant contract, and
  the contract's first dependency is a legal status — the code can be
  finished against a scripted bank, but the sandbox itself needs the
  business account, so P4 is the phase that really waits
- honey from one's own hives is agricultural production: tax-exempt for
  a natural person, 7% (not trade's 10%) under turnover tax for an IE,
  and the distinction collapses the moment anything not self-produced
  is sold — a product-catalog rule with a tax consequence
- the storefront's two-facts model (`payment_method` chosen by the
  customer, `payment_status` written only through one store method)
  is what makes the freeze free: nothing is torn out, a provider is
  added later behind the `PaymentProvider` seam
- the checkout still defaults to `card`, a method nobody can collect
  on while frozen — a state to settle on thaw or before (see the
  freeze note in BACKLOG §3)
**Questions / to revisit:**
- IE or natural person — the family's; the accountant questions are
  listed in PAPERWORK §6
- does "own honey through own website" count as the micro regime's
  e-commerce exclusion? (the 0% vs 7% question)
- the July-2026 14-day withdrawal right's food exceptions — needed
  before the return policy is written

---

## 2026-09-04 — Backlog §1 closes for real: the operator half

**Worked on:** the operator checklist — backups + first restore drill,
prod seed and admin, tailnet key expiry, Telegram, Resend mail, Google
sign-in — done on the laptop and in dashboards. The last one, `www`,
was done live: CNAME (proxied) + a Redirect Rule, then **Always Use
HTTPS** to close the scheme hole. Verified from here with `curl`:
`http://www/shop?lang=hy` → `https://www/…` → `https://mountainbreath.net/shop?lang=hy`
→ `200`. Runbook step 14 rewritten to the dashboard that actually
exists (the template opens a *wildcard* form, not the expression editor
step 14 described), plus the Always Use HTTPS step and its loop
warning. §1 is closed; the `dev` → `master` merge dropped from the list
as ordinary practice rather than a tracked item.

**Learned:**
- *A redirect rule matches a string, not an intent.* `https://www.*`
  reads as "redirect www" but literally means "redirect www, only when
  the visitor already used https" — leaving `http://www.…` to be served
  as a second hostname, the exact duplicate-content case decision #106
  exists to prevent. The wildcard capture `${1}` and the separate
  **Preserve query string** checkbox are the same lesson twice: the
  matched string and the reconstructed string are two different things,
  and everything not explicitly carried across is dropped.
- *Proxied vs DNS-only is permission, not routing.* Grey and orange
  cloud resolve to the same place; only the orange one gives Cloudflare
  a chance to run a rule at all. No C++ analogue — the closest is that
  a hook has to be installed before it can fire.
- *A config warning is answered by a fact stored elsewhere.*
  Cloudflare's `ERR_TOO_MANY_REDIRECTS` warning can only be resolved by
  reading the origin, and the answer was `listen 80;` with no `return
  301 https://` in nginx.conf. Same reflex as tracing an assertion to
  whoever sets the value instead of reasoning about what it "should" be.
- *"Always Use HTTPS" is a redirect, not encryption.* It adds no
  safety by itself; it normalizes every request to one scheme before
  your own rules look at it — boundary normalization, the same
  discipline as validating at the API edge instead of in each handler.
- *Tunnels make the SSL/TLS encryption mode moot.* Full (strict)
  concerns how Cloudflare dials an origin; `cloudflared` dials
  outward, so there is no inbound connection to secure and no origin
  certificate to validate.

**Questions / to revisit:**
- The two-hop http path is edge-answered and cheap, but an HSTS header
  would let browsers skip the first hop entirely. HSTS belongs with the
  §5 security-headers item — and its `max-age` is a promise that is
  painful to retract, so it wants its own session, not a dashboard
  toggle in passing.

## 2026-09-03 — Backlog §1 closes on Claude's side: Google prod sign-in, www, CI hygiene

**Worked on:** the three §1 lines that were runbook or CI work rather
than features. Runbook step 13 (Google sign-in in production: the exact
redirect URI `MB_PUBLIC_URL` + `/api/v1/auth/oauth/google/callback`,
the consent screen leaving Testing mode, the `.env` lines, the test and
its one failure signature). Step 14: `www` becomes a Cloudflare redirect
rule to the apex (decision #106) instead of the second tunnel hostname
the backlog had assumed. A one-line seed-and-admin check under step 8.
CI: the deploy job's checkout on v5 like the rest, and the Playwright
browser cached by the lockfile's Playwright version. BACKLOG §1
restructured: shipped lines on top, then an ordered operator checklist
of everything only the developer can do.

**Learned:**
- *Read the app before adding a hostname* — the plan said "add www in
  the tunnel, 30 seconds"; the canonical tags read
  `window.location.origin`, so that would have published two canonical
  URLs per page. A redirect at the edge is the right shape, and it never
  touches the laptop. The 30-second task was 30 seconds of the wrong
  thing.
- *Cache keys name the thing that invalidates them* — keying the
  browser cache by the Playwright version from the lockfile means a
  Playwright bump misses once and nothing else ever does; hashing the
  whole lockfile would throw the cache away on every unrelated bump.
- *`playwright install` is idempotent* — with the build already in
  `~/.cache/ms-playwright` it downloads nothing, so the cache step needs
  no conditional around the install step.
- *An operator checklist is a deliverable* — the residue of a go-live is
  mostly dashboard clicks and files no commit can create; writing them
  as an ordered list with a proof step each ("a reset mail to yourself",
  "curl shows 301") is what turns "done on Claude's side" into done.

**Questions / to revisit:**
- Google's console keeps renaming the consent-screen pages; step 13
  names both the old and the new path, and will need a refresh when the
  next rename lands.
- The www redirect leaves the tunnel with one hostname; if a `shop.` or
  `admin.` name ever appears, decide then whether it is a redirect or a
  route.

---

## 2026-09-03 — Backlog §1: alerts reach a phone (decision #105)

**Worked on:** the Telegram receiver, and the design question it
raised: how does a deployment-specific value get into a config file
whose program expands no environment variables? Answer: compose renders
it — `configs: content:` in the prod compose is interpolated like the
rest of the file, so `TELEGRAM_CHAT_ID` from `.env` lands in
Alertmanager's config with no second templating layer. The bot token is
a compose `secrets:` file (git-ignored), referenced by path. An HTML
message template (`telegram.tmpl`) pipes annotations through `html`.
New `deploy/alert.sh` fires or resolves an alert through Alertmanager's
v2 API; `backup.sh` uses it — the ERR trap fires `BackupFailed`, a good
run resolves it. Runbook step 12 (BotFather → token → chat id → `.env`
→ a synthetic alert as the test), decision #105, the CI deploy carries
`alert.sh` and checks for the token before `up`.

**Rehearsed:** compose rendered the config with dummy values and refused
without the chat id; `amtool check-config` accepted the rendered file; a
throwaway Alertmanager with the template and a dummy token received a
synthetic DBPoolSaturated (its description contains a `>`), executed
the template and reached Telegram's API (404 for the dummy token — the
expected failure, one step past the template). `alert.sh` fire/resolve
round-tripped against the local stack's Alertmanager; `backup.sh` with a
wrong volume fired `BackupFailed`, a good run resolved it, an empty URL
skipped, an unreachable one warned with the exit code untouched. The
token guard, run through `docker compose run`: absent file → exit 1
with the message, empty file → exit 1, real file → Alertmanager up.

**Found:** my first draft claimed a missing secret file "fails `up`
loudly". A probe showed the opposite — compose logs one warning, mounts
an empty *directory* at the secret's path, and carries on; Alertmanager
reads `bot_token_file` only at its first notification. The channel
would have been silently dead, the failure mode #103 had just named
"the bug that matters". The guard now lives in the container's
entrypoint and in the deploy job, and the docs say what is true.

**Found, an hour later, on the laptop:** the `:?` on `TELEGRAM_CHAT_ID`
made *every* compose command against the prod file fail until the value
existed — the first `bash deploy/backup.sh` died at its `compose exec`
with the alerting error. Mandatory-by-`:?` is right for values the
stack cannot run without (the database password) and wrong for a side
feature: it coupled backups, logs and a restore on a fresh machine to
the alert channel. Replaced by a rendered placeholder plus the same two
guards the token has (container entrypoint, deploy job). The rule:
`:?` is a statement about the whole stack, not about one service.

**Found, at the first real alert:** `Notify attempt failed … permission
denied` on the token file. The image runs Alertmanager as `nobody` (uid
65534); a bind mount carries the host's owner and mode into the
container, so the runbook's `chmod 600` file owned by `capybara` was
present, non-empty — and unreadable. The guard's `-f`/`-s` tests need
no read permission (they stat), so it had let the container start;
`-r`, which asks "can *this* user read it", is the test that matches
the question. Runbook: `chown 65534:65534` + `chmod 400`. Three findings
in one feature, each from running it for real: the probe, the laptop,
the first notification. Nothing replaces the real path.

**Learned:**
- *Where a value is rendered is an architecture choice* — Alertmanager
  and Prometheus refuse env expansion on purpose (a config should be
  inspectable, not dependent on a process environment), so the renderer
  must live one level up. Compose already is that level; an init
  container would have been a second one.
- *Secrets as files, not env vars* — an env var leaks into `docker
  inspect`, `/proc/<pid>/environ` and every child process; a 0600 file
  leaks to nobody but its reader. Compose `secrets:` gives the file a
  name and a fixed mount path.
- *But verify the claimed failure mode* — "compose secrets fail loudly
  when missing" sounded right and was false; a five-line probe compose
  file settled it in a minute. The same directory-instead-of-file trap
  as `docker run -v` with a missing path (#103), wearing a nicer name.
- *One road for everything that pages* — pushing the backup's failure
  INTO Alertmanager (an alert is a labelled time span: `startsAt`,
  `endsAt`) rather than posting to Telegram directly buys grouping,
  silences, `repeat_interval` and the resolved message for free, and
  keeps one token holder. The store layer for SQL, again.
- *An alert is a span, a notification is an event* — fire = open a
  24-hour span, resolve = close it now, same labels = same alert. A
  failing backup wants the span: it nags every 4 h until the next
  success, where one message is read once and forgotten.
- *`sh -c 'script' -- ARGS`, second appearance* — `--` becomes `$0` and
  the arguments arrive as `"$@"` for the `exec`; in compose the dollar
  is written `$$` so interpolation leaves it alone. Same idiom as
  `restore.sh`'s `pgtool`, now guarding an entrypoint.
- *`test -s` is true for a directory* — a directory has a size, so the
  guard needs `-f` too. The kind of detail a probe finds and a review
  does not.
- *Parse modes bite* — Telegram's MarkdownV2 rejects unescaped `-`,
  `.` and `>`; HTML with `| html` on every annotation is the honest
  choice, because DBPoolSaturated's description already contains a `>`.
- *Verify the rendering, not the source* — `docker compose config` →
  extract the block → `amtool check-config` → a throwaway Alertmanager
  executing the real template against the real API. Each layer could
  lie alone.

**Questions / to revisit:**
- A backup that never RUNS (timer disabled, script killed before its
  trap) pages nobody: a "backup too old" rule needs a metric —
  node_exporter's textfile collector with a last-success timestamp
  written by `backup.sh`, when host metrics arrive (§5, observability
  round two).
- `alert.sh` builds its JSON by string; a summary containing a double
  quote would break it. Fine for our own callers — `jq` the day it
  carries user text.
- The dev stack's `alertmanager.yml` and the prod inline config
  duplicate four route lines; tolerable, and one drifts silently if it
  grows.

---

## 2026-09-03 — Backlog §1: production mail through a real relay (decision #104)

**Worked on:** the SMTP-relay line. Reading the mailer before touching
config showed the config-only reading was wrong: `smtp.SendMail` has no
timeout, and every handler sends synchronously before answering the
browser, so a stalled internet relay would hold a checkout open with no
limit; it also cannot do implicit TLS on port 465. `mail.SMTP.Send` now
drives `net/smtp`'s Client by hand — a 10 s deadline on the connection
covering dial, TLS, AUTH and DATA; implicit TLS when the port says 465,
STARTTLS whenever the relay offers it; credentials refused over
plaintext with no localhost exemption. Ten tests against a scripted
relay on 127.0.0.1 (a self-signed authority handed in through unexported
hooks) pin the plaintext path Mailpit covers daily and the TLS/AUTH/
deadline paths it never does. Provider chosen after checking the facts:
Resend over SMTP (3,000/month, 100/day, no branding; Brevo's free plan
stamps a sticker on every message). Inbound for `hive@mountainbreath.net`
via Cloudflare Email Routing. Runbook step 11 with the SPF/DKIM/DMARC
walk-through; env examples updated. Operator half in BACKLOG §1.

**Learned:**
- *"Config-only" is a hypothesis to test against the code* — the mailer
  comment itself had deferred the timeout question to "when a slow
  provider exists"; the provider arriving is the trigger, and reading
  the call sites (all synchronous, all non-fatal) made the risk concrete.
- *Drop one level below the convenience wrapper* — `smtp.SendMail` is a
  thirty-line function over `smtp.Client`; re-doing its seven steps by
  hand costs little and buys a deadline and a TLS mode it lacks. The
  same move as replacing `std::async` with a `std::thread` you can join
  on your own terms.
- *One absolute deadline beats many timeouts* — `conn.SetDeadline` is an
  instant, inherited by every later Read and Write, so the handshake,
  AUTH and the body all share it with no per-step plumbing. A
  `steady_clock::time_point` checked by every blocking call, rather than
  a duration threaded through each function.
- *Transport security follows the port* — 465 is TLS from the first
  byte; everything else negotiates with STARTTLS. Mail clients have
  encoded this convention for twenty years; encoding it once in
  `wantsImplicitTLS` makes the config a plain host:port.
- *Refuse, don't accommodate* — a relay that wants a password but
  offers no TLS is an error, not a fallback. `net/smtp` agrees but
  exempts localhost; dropping the exemption makes the rule uniform and,
  usefully, testable on 127.0.0.1.
- *The relay's verdict arrives at `Close`* — the DATA writer's Write
  succeeding means nothing; the 250 or 554 comes back when the
  end-of-data marker is sent. Errors have addresses in a protocol.
- *Test what dev cannot exercise* — Mailpit proves plaintext SMTP every
  day; STARTTLS, implicit TLS, AUTH and a stalled relay needed a
  scripted server and a minted certificate. Sixty lines of fake relay
  is cheap next to a first-real-relay surprise (the E8 subject-encoding
  bug was exactly that class).
- *Unexported test hooks over exported knobs* — `rootCAs` and
  `implicitTLS` are fields a test in the same package can set and
  production cannot see; the public surface stays host:port and
  credentials.
- *Deliverability is three DNS records* — SPF names who may send, DKIM
  lets receivers verify a signature, DMARC says what to do on failure.
  Resend keeps SPF on a `send` subdomain so the apex stays free for
  Cloudflare's inbound routing.
- *Verify vendor facts before writing a runbook* — ports, free-tier
  limits and the branding rule came from the providers' own pages, not
  memory; the Brevo sticker alone would have been an embarrassing
  password-reset email.

**Questions / to revisit:**
- 100 messages a day is fine for transactional mail and wrong for the
  §2 newsletter sender; that item inherits a batching-or-paid-tier
  decision.
- A relay outage still costs each affected request up to 10 s. If that
  ever shows in the latency dashboard, sending from a goroutine (or a
  tiny outbox table) is the next step — and an outbox would also
  survive a restart mid-send.
- Bounce and complaint handling: Resend reports them in its dashboard;
  nothing in the shop reads them yet.

---

## 2026-09-03 — Backlog §1: backups you can restore (decision #103)

**Worked on:** the backlog's first two lines, scoped as one session.
`deploy/backup.sh` grew from a `pg_dump | gzip` one-liner into the
shop's actual backup: a custom-format dump taken inside the container
and parse-checked with `pg_restore --list`; an archive of the uploads
volume, written only when a fingerprint of its file list changes; an
optional rclone copy to Cloudflare R2 (remote dumps aged out only after
a successful upload); count-based local retention. New
`deploy/restore.sh`: `--drill` restores into a scratch database inside
the running Postgres, compares row counts with live, reads the uploads
archive back, and drops the scratch database from an EXIT trap;
`--real` is the typed-confirmation disaster path (stop api → drop and
recreate from the dump → replace the volume → `up -d`, which lets the
migrate job carry the schema forward). A systemd timer replaces the
cron line. Runbooks rewritten (DEPLOYMENT.md step 7 + 7b,
DEPLOYMENT_HOME.md §10); the CI deploy's scp now carries the scripts and
units to the server. Laptop-side install and the first real drill are
the operator's, listed in BACKLOG §1.

**Rehearsed** on the Windows dev machine against the dev stack: backup
in under ten seconds (112 KB dump, 2.5 MB uploads archive from a
read-only volume); the drill restored 214 archive entries and reported
8 products / 340 orders / 43 users / schema 27 on both sides and 4
files in the archive; a second run skipped the unchanged uploads; a
dump truncated mid-data failed the restore with the scratch database
gone afterwards; a truncated uploads archive failed the drill; a
misspelled volume name failed the backup at the guard.

**Learned:**
- *A backup is defined by what the restore needs, not by what is easy
  to dump* — the old script covered Postgres only; product photos and
  videos live in a volume, so its restore would have yielded a catalog
  of broken images. Enumerate the state before choosing tools.
- *Verify at write time what you can* — `pg_restore --list` proves the
  archive parses tonight; a corrupt file becomes a failed backup run,
  not a discovery on the worst day. Same instinct as testing a
  migration's down path while nothing depends on it.
- *Custom format vs plain SQL* — a plain script can only be replayed
  whole through psql; the custom archive has a table of contents,
  restores in part or in a different order, and gives a drill
  `--exit-on-error`. Roughly an object file with a symbol table vs
  source you can only recompile from the top.
- *Write-then-rename is the file system's transaction* — dump to
  `.part`, `mv` on success: a run killed halfway never leaves a
  plausible-looking truncated file. A compiler writing `foo.o.tmp` and
  renaming does the same.
- *Age-based pruning has a failure mode; count-based cannot* — "delete
  older than 14 days", run by anything independent of a successful
  backup (a separate cron, a bucket lifecycle rule), keeps deleting
  after backups silently stop, until nothing is left. Keeping the newest
  N can never empty the directory. The remote prune IS age-based, but
  `set -e` ordering puts it strictly behind a successful upload — the
  same guarantee spelled differently.
- *`trap … EXIT` is bash's destructor* — the scratch database is dropped
  whether the drill passes, fails, or is interrupted; the C++ reflex
  (RAII, `scope_exit`) has a shell spelling.
- *`docker run -v name:/path` creates a missing volume silently* — a
  typo would have archived an empty directory nightly and reported
  success. `docker volume inspect` first turns the typo into a loud
  failure. Silent success is the backup bug that matters.
- *Change detection by fingerprint* — hashing the sorted (path, size,
  mtime) list decides whether the volume needs a new archive; the reward
  is fourteen nights of dumps beside one or two uploads tarballs. It is
  `make`'s mtime check generalised to a whole directory.
- *systemd timers over cron for a machine that sleeps* —
  `Persistent=true` runs the missed 03:30 job at next boot; cron skips
  the night. journald logging and `list-timers` come free.
- *Environment defaults make one script serve prod and rehearsal* —
  every path and name is `${MB_X:-prod default}`, so the dev-stack drill
  runs the same code path, not a mock of it. Two Windows detours: GNU
  tar parses `C:/…` as "host C" (the old remote-tape syntax), so the
  archive is fed on stdin instead of by path; and `MSYS_NO_PATHCONV=1`
  stops Git Bash rewriting `/src` into a Program Files path before
  docker sees it.
- *A swallowed error is a passing test that lies* — the first drill
  printed PASSED with "0 files" because `|| true` had hidden tar's
  failure. Decide per command whether failure is acceptable; a blanket
  `|| true` on a verification step defeats the verification.
- *`sh -c '… "$@"' sh ARGS`* — the idiom for handing arguments into a
  container command without a second layer of quoting: the word after
  the script is `$0`, the rest arrive as `"$@"`, and `$POSTGRES_USER`
  expands inside the container, where it is defined.

**Questions / to revisit:**
- A failed timer run is visible only in `journalctl` / `systemctl
  --failed` until the Telegram receiver exists (§1's alerts item);
  `OnFailure=` on the service is the hook for it.
- The uploads tarball is not transactional with the dump: a photo
  uploaded during the tar could be captured half-written. At 03:30 on a
  family shop that is theoretical; the fix, if ever needed, is archiving
  only files older than the dump's start time.
- Remote uploads archives are never pruned. Bounded by "written only on
  change", but a year of weekly photo sessions is worth an `rclone ls`
  now and then.

---

## 2026-09-03 — Post-launch consolidation: one backlog (decision #102)

**Worked on:** the day-after-launch paperwork. A full re-read of every
plan (PROJECT_PLAN 9–11, PLAN_ERA_2's open decision, PLAN_ERA_3 F1–F6,
PLAN_ACCOUNT deferrals) plus every "Questions / to revisit" since the
08-15 audit → **docs/BACKLOG.md**, the single home of open work (7
sections: go-live residue, launch content, payments, UX-by-evidence,
engineering debts, a tripwire table with named firing events, a learning
shelf). The era plans were cleared of open items — each keeps its
history, goals and done-whens, with per-item pointers into the backlog;
Phase 9's two-era-stale FROZEN note replaced by what actually shipped;
Phase 11 retired as parking lot; CLAUDE.md now steers to BACKLOG.md.

**Learned:**
- *Plans drift in two directions* — the 08-15 audit found gaps no doc
  recorded (under-documentation), and three weeks later its own F1
  described a road not taken (over-specification aged into fiction:
  "Cloudflare Tunnel considered and declined" was the live
  architecture's exact opposite). Consolidation is re-basing the plan
  onto reality, like a rebase onto a moved main.
- *A backlog needs an exit rule to stay trustworthy* — leave by
  shipping (tick + decision number) or rejection (strike + reason);
  anything else and the list rots back into folklore.
- *Tripwires ≠ tasks* — "do X" and "decide X when event Y fires" rot
  differently; giving the latter their own table with named firing
  events keeps them from masquerading as work or being deleted as
  stale.
- *The reconciliation section (§0) is the audit's receipt* — recording
  what closed differently than planned (#99, #100/#101) is what makes
  the next audit cheap.

---

## 2026-09-02 — Phase 9: home server behind CGNAT → Cloudflare tunnel (decision #100, reversing #12)

**Worked on:** the hosting decision that unblocks Phase 9, twice. Plan A
(a laptop + DuckDNS + router port forwarding) was fully built, then
killed by a reality check and discarded: the ISP's router-facing address
turned out to be private (`192.168.197.84` on the ZTE F673AV9's WAN row)
— CGNAT, no IPv6, inbound impossible at any setting. Plan B shipped:
laptop + owned domain + Cloudflare **named tunnel**. `deploy/
docker-compose.prod.yml` swaps Caddy for an outbound-only `cloudflared`
connector (token in `.env`, hostname→`web:80` routing in the Cloudflare
dashboard), gains `MB_PUBLIC_URL: https://${DOMAIN}` and the E8 mail/
OAuth pass-through; the CI deploy job joins the tailnet as an ephemeral
`tag:ci` node (Tailscale GitHub Action) so SSH-push CD works with no
public SSH; new runbook `docs/DEPLOYMENT_HOME.md` (laptop-as-server
systemd/BIOS settings, hardening shrunk to "ufw allows only OpenSSH",
domain + tunnel walkthrough, CI secrets, backups over tailnet).

**Learned:**
- *`ifconfig.me` proves egress, not ingress* — the outside world reflects
  the ISP's NAT exit; only the router's own WAN interface row says
  whether inbound traffic can ever reach you. Diagnosis chain that
  settled it: public IP from inside → `tracert -d` shows a *private* hop
  beyond the router → the router's WAN row shows RFC1918. Each step
  narrowed; only the last was conclusive.
- *Same symptom, two diagnoses* — at another site a private WAN IP meant
  double NAT (a mesh router behind the ISP box): fixable free with
  DMZ/bridge. One router deep, it means CGNAT: fixable only by the ISP.
- *CGNAT needn't use `100.64/10`* — this ISP builds it from plain
  `192.168.x` space. Address class matters, not the label.
- *Outbound-only tunneling inverts reachability* — cloudflared (public
  web) and Tailscale (management) both dial out and let traffic ride
  back down the open connection; NAT never sees an inbound SYN. The C++
  analogy is dependency inversion, applied to packets.
- *TLS termination is a location decision* — the visitor's padlock only
  proves the browser↔edge leg; who holds the private key (our Caddy vs
  Cloudflare's edge) is architecture, invisible to users. #12 chose
  end-to-end; #100 knowingly trades it because the tunnel's edge
  termination is what CGNAT left on the table.
- *Config can live outside the repo* — the tunnel's hostname→service
  routing is dashboard state, not a file; the compose service holds only
  a token saying "I am that tunnel". Worth remembering when something
  "isn't in the repo but works".
- *A laptop is a server with a built-in UPS* — once logind lid handling
  is ignored, sleep targets are `mask`ed (un-startable even as a
  dependency, unlike `disable`), and BIOS restores power-on after AC
  loss.

**Outcome (same day):** first boot on the laptop succeeded after one
detour — the generated base64 `POSTGRES_PASSWORD` contained `/`, which
lawfully re-segmented the migrate DSN (the URL parser read `mb` as host
and the password's first chunk as the port; fixed by `openssl rand -hex`,
runbook amended) — and **https://mountainbreath.net went live**, served
through Cloudflare's Yerevan edge from the CGNAT'd laptop.

**Also worked on (same day):** the dev→master PR tripped the two
PR-only CI gates — first e2e+Lighthouse run since Aug 21, so it audited
everything merged since. e2e: `getByRole('button', {name:'Add to cart'})`
now matches 5 buttons (buy box + four related-card quick-adds) — fixed
with `/^Add to cart — /`, the buy box being the only one quoting the
price. Lighthouse: product page 0.82 < 0.85 budget, caused by one 0.36
CLS event — the one-line "Loading…" state let the footer paint high, and
the arriving content hurled it ~1500px; replaced with a skeleton that
reserves the loaded layout's real shape (`role="status"`, gallery's
`h-130` box mirrored).

**Learned (CI gates):**
- *Playwright's `getByRole` name is substring + case-insensitive by
  default*, and strict mode refuses ambiguity instead of guessing — the
  failure names the design flaw in the locator, not in the page.
- *CLS only scores shifts inside the viewport* — so a skeleton needn't
  mirror the whole page, just reserve the first truthful screenful; the
  footer below the fold can move freely.
- *Expensive CI gates that run only on PRs audit the accumulated delta,
  not the last commit* — the failure list is "everything since the last
  PR", which is why the culprits predated the deploy commit that
  triggered the run.
- *Second round: the specs, not the app, were stale* — the account-area
  redesign (A1–A3) renamed headings ("My orders", "Wishlist",
  "Addresses") and replaced the header's Account link with the menu
  button; the canvas arbitrated every rename (rule #16) and the app
  matched it each time, so the tests moved. Playwright's
  `error-context.md` snapshot (page DOM at failure) made each fix a
  read, not a guess — and running the two specs locally against the dev
  stack beat 12-minute CI round-trips.

**CD shipped (same day, evening):** the first automated deploy landed
after a five-failure debugging arc, each error dying strictly deeper
than the last:
1. *scp: `lookup homeserver: no such host`* — Docker container actions
   inherit the host's ROUTES but not its RESOLVER; MagicDNS names don't
   exist inside them → `DEPLOY_HOST` became the stable tailnet IP.
2. *`dial tcp :22: i/o timeout` after one success* — the laptop is
   DERP-relayed (double NAT + CGNAT), first contact takes tens of
   seconds; the action's 30s default dial assumed a datacenter →
   `timeout: 120s`, `command_timeout: 20m`.
3. *e2e flake on a twice-green spec* — congested runner (60s test
   timeout tripped); rerun, no code change. Distinguish page-vs-ruler
   before "fixing".
4. *Still unreachable* → added a gate step: `tailscale ping` from the
   runner HOST (warms the WireGuard session the container reuses) +
   `nc -z` loop with a readable error. The gate's "Logged out." output
   exposed that the Tailscale action reports success even when
   `tailscale up` fails every retry.
5. *`400: requested tags [tag:ci] are invalid or not permitted`* —
   worked at 15:34, rejected at 17:15, same code = external state
   drift: the ACL's tagOwners had been edited around, orphaning the
   OAuth client's tag binding (validated at issuance, like a dangling
   pointer to a reallocated object). Fresh OAuth client → deploy green
   in 1m10s, gate warmed the relay in 24s.

**Questions / to revisit:**
- ~~Which domain to buy~~ → `mountainbreath.net` (Namecheap), delegated
  to Cloudflare (aragorn/eva NS) and Active the same day.
- Off-machine backup automation (currently a manual `scp` over tailnet).
- Dead i18n keys the A-phases left behind (`ordersTitle`, `account.title`
  "Your account", `addresses.title` "Address book") — a cleanup sweep.
- CI e2e re-downloads the Playwright browser every run (~1 min); an
  actions/cache on `~/.cache/ms-playwright` keyed by the Playwright
  version would trim it if run time starts to matter.
- One day on a VPS: keep the tunnel, or reinstate Caddy (kept
  `deploy/Caddyfile`) and reclaim end-to-end TLS.

---

## 2026-08-20 — Product media: 3 photos + a video, and the hover slideshow (decision #99)

**Worked on:** every product can now hold up to three photos and one short
video. The video is a `product_images` row with a new `kind` column
(migration 000026) — same upload/delete/alt machinery as photos, different
constraints: a partial unique index caps it at one per product, a CHECK
keeps it from ever being the hero. The photo cap lives in the store's
`AddProductImage` transaction under a `FOR UPDATE` lock. A new
`POST /admin/products/{id}/video` endpoint (50 MB, MP4/WebM, sniffed);
`VideoEditor` in the admin content editor; the video as the gallery's last
tab (pausing on switch-away). Cards on the shop grid, home page, related
panel and wishlist now carry `images: [{url, alt}]` and cycle their photos
under the cursor via a shared `useHoverSlideshow` hook — inert on touch,
under `prefers-reduced-motion`, and for single-photo products. Migration
000027 finally dropped `products.image_url`. Seeded three products with
SVG-data-URI galleries so dev and Playwright have something to cycle.

**Learned:**
- *Tagged rows vs a second table* — SQL's version of a tagged union: one
  table, a `kind` discriminator, and per-tag CHECK constraints. Chosen here
  because the video's row shape is a photo's row shape; only the RULES
  differ, and rules are what constraints are for. The reward was concrete:
  the delete endpoint, the alt translations and the cascade worked for the
  video with zero new code.
- *What the DB can declare vs what it can only witness* — "at most one
  video" is a partial unique index; "at most three photos" is a COUNT, and
  a count can only be made true under a lock (`SELECT … FOR UPDATE`, then
  `INSERT … SELECT … HAVING count(*) < 3`). Same shape as checkout's
  oversell defence and #96's last-admin rule: the third time this lesson
  has appeared, each time wearing a different table.
- *Adding a constraint means auditing old writers* — the video-not-primary
  CHECK turned two existing store paths into latent 500s: hero-promotion
  on delete would have promoted the video, and the reorder UPDATE would
  have let a client flag it primary. A constraint is not "added"; it is
  added AGAINST every query that touches the table.
- *Go's MP4 sniffing is brand-narrow* — `http.DetectContentType` says
  `video/mp4` only for `ftyp` brands starting `mp4`; phone-recorded files
  are `isom`/`avc1` and sniff as `application/octet-stream`. The fix is a
  12-byte container check, and a test that would have caught the rejection
  of every real-world upload.
- *`matchMedia` as a capability gate* — `(hover: hover) and (pointer:
  fine)` is the honest "does this device have a cursor?" question; on
  touch, a tap fires `mouseenter` with no leave ever coming. Checking at
  hover time instead of mount means an OS toggle is honoured without
  listeners.
- *The e2e caught what jsdom could not* — the stretched-link overlay
  (`::after` covering the card) is the real hit target over the photo, so
  hover handlers on the image container never fire in a browser; jsdom's
  synthetic events happily lied about it. Handlers moved to the `<article>`.
  A real pointer in a real browser is a different instrument, not a slower
  copy of the unit test.

**Questions / to revisit:**
- Real photos and clips are still the family's to shoot — the seed swatches
  prove the mechanics, not the shop.
- If video files grow, `preload="metadata"` + Range requests are already
  served by `http.FileServer`; a poster frame (extracted at upload) would
  be the next quality step.

**Worked on:** the home hero's placeholder (hatch texture + label) replaced
by an actual photo of a honey jar — F3's first visible dent. The file was
resized 1536²→1024² and recompressed (424→140 KB) before entering the
repo, imported from `src/assets` (not `public/`) so Vite fingerprints it
(`hero-honey-jar-BmWpERmH.jpg` in the build), rendered with a translated
alt ×3 locales, explicit `width`/`height`, and `fetchPriority="high"`.
The hero container lost its blanket `aria-hidden`: a real product photo is
information, only the glow and the stamp stay decorative. Honesty note in
the plan: the image is AI-generated — the placeholder *look* is gone, but
F3's photography line stays open for the family's real shots.

**Learned:**
- *`src/assets` vs `public/`* — an imported asset joins the build and gets
  a content-hashed name (cache forever, self-busting on change); `public/`
  files keep stable URLs but the cache must be managed by hand. Import
  unless something external needs the URL fixed.
- *Explicit `width`/`height` on `<img>`* — the browser reserves the box
  before any byte arrives, so text doesn't reflow when the photo lands;
  CSS still wins for the displayed size (the attributes set intrinsic
  ratio, not layout).
- *`fetchPriority="high"`* — a hint to the preloader that this image is
  the page's largest contentful paint; React 19 forwards the camelCase
  prop (React 18 dropped it).
- *Hand-optimizing one image is fine; a pipeline is for many* — one
  System.Drawing resize replaced 424 KB with 140 KB; the F3 image
  pipeline item exists for when uploads do this automatically.

**Questions / to revisit:**
- AVIF/WebP with `<picture>`/`srcset` for the hero — deliberately left to
  the F3 pipeline item rather than hand-building one-offs.

---

## 2026-08-19 — Phase F2 closes: the privacy page stops lying

**Worked on:** the last and largest F2 item (decision #97) — account
deletion and the data view, the privacy page's two promises. The page's
own sentence was the spec: "Orders we must keep for bookkeeping as the
law requires; everything else goes." Migration 000025 makes
`orders.user_id` nullable (FK deliberately stays RESTRICT);
`DeleteAccount` is one transaction — detach orders, delete reviews,
remove the newsletter row, let the FK graph cascade sessions / carts /
wishlist / addresses / tokens / identities / redemptions; the last admin
is refused (#96's guard — a deleted admin is a demoted admin with extra
steps). GET `/account/data` composes the screens' own store reads into
one JSON. The settings screen's honest stub became the real flow:
password-confirmed (OAuth-only accounts, hash '' by construction, need
none), armed like the address book's remove, with "Download my data"
beside it. **Phase F2 is complete** — the family runs the store without
psql, and the privacy page tells no lies.

**Learned:**
- *Published copy is a requirement with a deadline* — the audit treated
  the privacy page as a contract, and its sentence translated directly
  into transaction steps. Prose and schema can be the same document at
  different altitudes.
- *RESTRICT is a question addressed to the future* — both RESTRICT
  constraints (orders, reviews) existed precisely so that whoever built
  deletion HAD to answer them. The schema doesn't make the decision; it
  refuses to let you skip it. Detach one, delete the other — opposite
  answers, both forced.
- *An export that reuses the screens' reads cannot drift* — assembling
  /account/data from special queries would create a second truth; using
  ListOrdersByUser/ListWishlist/etc. means "what we show you" and "what
  we export about you" are the same code path.
- *Nullable-in, zero-out is a boundary decision* — orders.user_id NULL in
  SQL surfaces as 0 in Go (no valid id is 0), scanned via a pointer at
  exactly one place (scanOrder). And the INNER→LEFT join on the admin
  list was the hidden second half of "orders survive": surviving rows an
  INNER join hides are only half-survived.
- *Cache clear ≠ cache invalidate* — after deletion the client calls
  qc.clear(), not invalidateQueries: every cached fact describes an
  account that no longer exists, and "stale, please refetch" would just
  collect 401s.
- *Re-auth scales with irreversibility* — password change asks for the
  password, deletion asks armed + password; OAuth-only accounts have no
  password BY CONSTRUCTION (hash ''), so the design must say what their
  equivalent is (the provider-vouched session) rather than pretend the
  field exists.

**Questions / to revisit:**
- The data view returns JSON only; a human-readable HTML rendering was
  skipped. Enough for the promise, or does F3's content pass want a
  friendlier export?
- Detached orders are invisible to their former owner (no account) but
  visible to admins. If a deleted customer writes in about an old order,
  the lookup is by order id or ship-to name — is that workable for the
  family, or does deletion want an anonymized order-lookup token printed
  in the goodbye screen?

## 2026-08-19 — Phase F2, part six: the admin seat gets a lock

**Worked on:** user administration (decision #96) — the Era I "promote
yourself with psql" step retired. GET `/admin/users` (everyone, newest
first, order counts, no password material on the wire) and
PATCH `/admin/users/{id}/role`, with the shop's one role invariant: at
least one admin, always. The demote path locks every admin row in id
order, counts AFTER the locks, and refuses the demotion that would land
on zero (409 `last_admin` — self-demotion included, as a special case of
the general rule, not its own rule). Admin Users tab with role badges,
a "(you)" marker, and the 409 explained. Scope deliberately narrow: roles
only — no creation, deletion, or profile edits from the admin surface.

**Learned:**
- *Count invariants are the third kind* — uniqueness gets an index,
  referential integrity gets an FK, but "at least N rows like this"
  can only be counted under locks (stock, promo caps, now admin seats:
  the same shape three times makes it a category, not a trick).
- *FOR UPDATE re-evaluates after the wait* — Postgres's EPQ means the
  second of two racing demotions doesn't act on its stale snapshot: rows
  that stopped matching `role='admin'` while it waited drop out of its
  locked set, so the post-wait count is truth. This is WHY
  lock-then-count works in READ COMMITTED.
- *Ordered locking, fourth appearance* — `ORDER BY id FOR UPDATE` so two
  demotions cannot deadlock; the checkout taught it, every multi-row
  lock since has repeated it. Deadlock avoidance is a property you
  re-prove at every new lock site, not a global setting.
- *Guard the general rule, get the special case free* — "the last admin
  cannot demote themself" needed no self-check: zero-admins is refused
  whoever asks, and self is just one asker. Guarding specifics one by
  one is how holes happen.
- *Race tests are cheap once the shape exists* — the two-goroutine
  demotion test is the 10-goroutine oversell test on a two-row table;
  the second concurrency test in a codebase costs a fraction of the
  first.

**Questions / to revisit:**
- The admin's own ['me'] cache invalidates on role change, but an admin
  demoted by ANOTHER admin keeps a live session with a stale role until
  refresh — requireAdmin re-reads the session's user per request, so the
  API is safe; only the UI lags. Is that acceptable slack, or should
  sessions be revoked on demotion (the settings screen's revoke-others
  machinery is adjacent)?

## 2026-08-19 — Phase F2, part five: categories grow up (and a two-era-old bug surfaces)

**Worked on:** category management (decision #95) — the editor's own
`GET /admin/categories` (raw English + translations), whole-value
`PUT /admin/categories/{id}`, `DELETE` for empty categories only, and a
positional `PUT /admin/categories/order`. The admin page gained move
arrows, edit-in-form, and delete with the 409 explained. "Delete or
deactivate" settled as delete-when-empty: no `is_active` column, because
nothing would read it.

**Found:** the category form and the Postman collection have sent
product-style NESTED translations (`{"hy": {"name": …}}`) since E1.5 at a
backend that decodes a FLAT map (`{"hy": …}`) — so creating a category
WITH a translation has 400'd from the UI this whole time. Nothing caught
it because handler tests speak to the backend in the backend's own shape,
frontend tests mock the client, and the seed writes SQL directly — every
layer was self-consistent, only the seam was wrong. Both senders now
speak flat.

**Learned:**
- *The constraint IS the check, deletion edition* — no SELECT-count
  before DELETE: a pre-check could race a concurrent product creation;
  the FK's RESTRICT cannot. Same lesson as E7's unique redemption index,
  third appearance (payment lock, cancel window, now this).
- *Editors need raw reads* — the storefront's locale-resolved list is
  exactly wrong for a form: an editor shown the resolved Armenian name
  would save it back as the English one. Adjacent reads, different
  questions, two endpoints.
- *Positional reorder beats client-computed sort keys* — the client sends
  meaning (an ordered list), the server derives the numbers (10, 20, 30),
  and all-or-nothing semantics stop a stale list from half-applying.
- *Cross-layer seams need cross-layer tests* — four self-consistent
  layers hid a broken handshake for two eras. The fix closes the gap;
  the OpenAPI/generated-client line in F6 is the systematic answer, and
  today is evidence for its priority.
- *Delete-or-deactivate is answered by references, not preference* —
  promos keep history (no delete), categories don't (delete when empty).
  The same question got opposite answers one day apart, both derived
  from what hangs off the row.

**Questions / to revisit:**
- Bump F6's OpenAPI + generated TS client line? Today's found bug is
  exactly the class it eliminates.

## 2026-08-19 — Phase F2, part four: promo codes get their admin

**Worked on:** the promo CRUD (decision #94) — E7's "revisit when three
codes stop being enough" line. GET/POST/PUT `/admin/promos`,
`ValidatePromoInput` in the domain, `ListPromos`/`CreatePromo`/`UpdatePromo`
in the store (normalized codes, `ErrPromoCodeTaken` from the upper()
index), and an admin Promos tab: list with kind/window/usage summaries, a
quick activate/deactivate toggle, and one form for create and edit
(majors-in-inputs like the variant editor, datetime-local at the edges).
Deliberately NO delete endpoint.

**Learned:**
- *Deletability is a schema question, not an endpoint question* —
  promo_redemptions CASCADEs off the code, so a hard delete erases the
  once-per-customer history and frees the text for reuse against a wiped
  record. The `active` flag was always the real off switch; CRUD grew up
  to mean list/create/update.
- *Mirror CHECK constraints as domain validation, on purpose* — the same
  rule lives twice (percent biconditional, window order, positive money),
  and that is double bookkeeping, not duplication: the DB is the last
  line of defence, the domain turns a would-be driver exception into
  field-keyed errors a form can attach.
- *Refuse the uselessly-storable* — a fixed code with no amount in any
  market is valid SQL and invalid business; validation rejects what could
  only ever manufacture "code doesn't work" support email.
- *Normalization belongs to the write too* — E7 normalized at apply and
  seed; storing anything but the canonical form from the admin would show
  a code no lookup uses. Same canon at every boundary, now including this
  one.
- *An N+1 with a written tripwire beats a premature batch* — ListPromos
  loads values per code; the comment names the day it changes (when the
  list outgrows a family's handful). Deliberate debt, recorded at the site.

**Questions / to revisit:**
- The quick activate/deactivate toggle round-trips the whole row (whole-
  value PUT). If a second quick-flip use case appears, is a PATCH-shaped
  partial update worth its second write path, or does whole-value stay?

## 2026-08-19 — Phase F2, part three: the customer's cancel button

**Worked on:** `POST /orders/{id}/cancel` — the customer's one
self-service transition, while the order is still `pending` (decision
#93). The admin's cancel and the customer's now share one transaction body
(`applyOrderStatusTx`: status write + history event + restock + promo
release), with different gates in front: the admin gets the machine's
rules, the customer gets ownership (existence-hiding 404) plus the
pending-only window (`ErrTooLateToCancel` → 409 `too_late_to_cancel`).
The cancelled letter goes out for self-cancels too, through the shared
`sendOrderStatusMail`. On the order page: the address book's armed-button
pattern (ask again, disarm after 3 s), pending orders only, with the 409
branch explaining "the hive already confirmed — get in touch" over the
freshly-refetched tracker. Canvas draws no cancel control, so the design
is ours (standing exception #2). ×3 locales.

**Learned:**
- *Permission is not transition* — the machine says confirmed → cancelled
  exists; policy says only the admin may drive it. Encoding the customer's
  window as its own domain function (rather than a second transition
  table) means the admin's arrows can grow without silently widening the
  customer's.
- *Check the policy under the same lock as the write* — the pending-only
  check runs under the cancel's own FOR UPDATE, so a concurrent admin
  confirmation cannot slip between "still pending?" and "cancel it".
  TOCTOU closed by construction, not by luck.
- *Extract the transaction body, keep the gates apart* — two doors, one
  room: `applyOrderStatusTx` holds the side effects both paths must never
  disagree on, while each caller keeps its own locking, validation, and
  error vocabulary.
- *Distinct sentinels earn distinct client copy* — `ErrTooLateToCancel`
  exists so the page can say "contact us" instead of a generic failure,
  while a stranger still sees only 404. Error design is UX design.
- *On a 409, refetch what refuted you* — the cancel hook invalidates the
  order caches on conflict: the truest thing to show under "too late" is
  the confirmed status that made it so.

**Questions / to revisit:**
- Should a cancelled-by-customer order be distinguishable from
  cancelled-by-admin in the history (an actor column on
  order_status_events)? Today both read "cancelled"; F4's webhook will add
  a third writer and may force the question.

## 2026-08-18 — Phase F2, part two: status-change emails (and the order learns its language)

**Worked on:** the second F2 item — confirmed/shipped/delivered/cancelled
now mail the customer through the existing Mailer. The prerequisite nothing
had recorded: WHOSE language? The trigger is the admin's request, so the
admin's negotiated locale is wrong by design. Migration 000024 snapshots
the checkout's locale onto the order (default `'en'` doubles as backfill);
`CreateOrder` widened from a bare `Currency` to `domain.View`; new
`GetUserByID` feeds the handler the email plus the `notify_order_updates`
toggle A5 shipped with exactly this sender promised (decision #87, honored;
decision #92 records the rest). Trilingual copy ×4 statuses, flagged for
F3's native review. No mail for `pending` (the confirmation letter is that
step) and none for payment flips.

**Learned:**
- *"In the order's locale" is a schema requirement, not a template
  argument* — a mail sent later than its trigger's request must read
  language from a recorded fact, and the only honest record is a snapshot
  at checkout, exactly like prices. Deferred sending changes where data
  must live.
- *The Parameter Object pays out on schedule* — View's comment promised
  "add a field without editing every signature again"; widening
  Currency→View cost one signature and a mechanical sed, not a redesign.
  The C++ analogue held: `const Options&` over growing positional args.
- *Preferences gate effects, not actions* — the toggle-off test pins that
  the status still changes and only the MAIL is suppressed; a preference
  that silently blocked the state change would be a bug wearing a
  setting's clothes.
- *Non-fatal side effects sit AFTER the commit and log instead of erroring*
  — same pattern as the confirmation mail, now stated twice, which makes
  it a rule: the transition happened; the letter about it is best-effort.
- *A fake graduates when there is something to observe* — UpdateOrderStatus
  was a bare ErrNotFound stub until a 200 had an observable consequence
  (the mail); then it started borrowing the domain's real transition table.

**Questions / to revisit:**
- The mail's link uses the legacy `/orders/{id}` path (A1's redirect covers
  it) — switch the mail builders to `/account/orders/{id}` someday, or keep
  legacy paths in emails that outlive URL schemes?

## 2026-08-18 — Phase F2 begins: the payment-status write path (Era III §1's top gap)

**Worked on:** the first Era III cut, exactly the one §4 nominated: E6
modelled `payment_status` as the orthogonal twin of order status and nobody
ever built the flip — a bank-transfer order could never become `paid`. Now:
a second tiny state machine in `domain` (`unpaid → paid → refunded`),
`store.UpdateOrderPaymentStatus` (same lock-validate-write skeleton as its
status sibling, minus every side effect), `PATCH /admin/orders/{id}/payment`,
mark-paid/mark-refunded buttons on the admin orders table, tests at all
three layers, decision #91.

**Learned:**
- *No backward arrows in money machines* — bookkeeping corrects a mistake
  with a compensating entry (the refund), never by erasing the fact, so
  `paid → unpaid` deliberately does not exist. Same reason the order
  machine has no undo; now stated as a principle rather than an accident.
- *Two orthogonal machines beat one merged enum* — a cancelled order can
  still owe a refund; combining parcel-state and money-state into one
  status would make that unrepresentable. C++ analogue: two small enums
  over one enum with every combination spelled out.
- *400 vs 409 is "not a word" vs "not from here"* — `ValidPaymentStatus`
  answers the request-shaped question (422-ish validation), the
  transition table answers the state-shaped one (409 conflict). Two
  functions because they back two different HTTP answers.
- *A behaving fake beats a stub when the brain lives in `domain`* — the
  fakeStore's payment method calls the same `ValidPaymentTransition` the
  real store calls, so handler tests walk 200/409/404 with zero duplicated
  logic. That's the payoff of the `api → domain ← store` layering, visible.
- *FOR UPDATE even for a two-statement flip* — two admins clicking
  paid/refunded at once could both read `unpaid` and both pass validation;
  the row lock serializes them. The checkout's reasoning at one row's scale.

**Questions / to revisit:**
- F4 will flip this same column from a provider webhook — does the webhook
  call the same store method, or does a provider event deserve its own
  recorded fact (a payments/events table) the way status transitions got one?

## 2026-08-18 — Phase A5: settings (canvas 10) — and the account plan closes

**Worked on:** migration 000023 (`full_name`, `phone`,
`notify_order_updates`), PATCH /account/profile (echoing the fresh
user), POST /account/password (current verified, other sessions
revoked), the notifications endpoints incl. the tokenless newsletter
unsubscribe, the canvas-10 screen (profile/password panels, language
links + currency display segments per #89, real+stub toggles via a new
`Switch`, the F2 delete stub), `lib/displayName` unifying identity in
the rail and header pill, strings ×3, tests at every layer. **PLAN_ACCOUNT
A1–A5 complete.**

**Learned:**

- **Two revocation policies, one sentence apart:** reset revokes ALL
  sessions (the password was suspect — the thief's cookie must die,
  even at the cost of the owner's); change-password revokes all EXCEPT
  the caller's (the owner is at the keyboard; logging them out punishes
  the right behaviour). The policy difference is the threat-model
  difference, recorded at the interface so neither gets "unified" later.
- **Wrong password ≠ unauthorized:** the failed bcrypt compare returns
  a FIELD error on current_password, not a 401 — the session
  authenticated fine; one input is wrong. HTTP status speaks about the
  request's standing, the body about the form.
- **Double opt-in forces a three-state toggle.** A boolean switch lies
  about the newsletter: between flip and inbox click the truthful state
  is "pending", so the API says none|pending|subscribed and the UI
  shows the middle state instead of pretending. Consent flows make
  binary UI dishonest.
- **A capability can have two keys.** Unsubscribe-by-token exists for
  the anonymous emailed link; unsubscribe-by-session exists because
  being signed in to the account IS proof of owning the email. Same
  row, two doors, each keyed to who is knocking.
- **`role="switch"` vs checkbox:** a switch takes effect immediately,
  a checkbox implies a form submitted later — the ARIA role encodes the
  timing contract, not the shape. Fourth popup/control pattern named in
  this project (combobox, disclosure, menu, switch), each chosen by JOB.
- **Echo the fresh resource from a PATCH** and the client can
  `setQueryData` instead of refetching — one round-trip saved, and the
  cache can never disagree with what the server just confirmed.

**Questions / to revisit:**
- F2: wire the delete button, and the status-change mailer must read
  BOTH `notify_order_updates` and the order's locale.
- The currency display preference is localStorage-only (#89) — promote
  to a users column only on a real two-devices complaint.

---

## 2026-08-18 — Phase A4: the addresses screen (canvas 09)

**Worked on:** migration 000022 (`addresses.leave_with_neighbour`,
decision #88), the flag through domain/store/API/book form, checkout
prefill widened to the full entry AND the checkout teaching the flag
back to the book, the canvas-09 card grid (note row, dashed add card,
two-step remove, pickup honest-stub), strings ×3, tests at every layer.

**Learned:**

- **Suggestion vs record, applied twice.** The address flag PREFILLS
  the checkout; the order still snapshots what was chosen. And the
  checkout writes the choice back to the book — prefill learns, the
  record freezes. Naming which columns are suggestions and which are
  records is what keeps the two from being conflated later.
- **A two-step arming button is a confirm without a dialog:** the same
  control re-labels to "Remove?" and disarms after three seconds — one
  tab stop, announced by its own text. Dialogs earn their cost when
  there is more to say than "are you sure?"; here there is not.
- **Testing time-and-state together needs BOTH act() and fake timers:**
  the timeout's setState is a React update, so advancing the clock
  outside act() leaves the re-render pending — and TanStack mutations
  run on microtasks, so asserting a DELETE right after click needs
  waitFor. Two different asynchronies, two different tools.
- **The mojibake trap is real and it is MINE too:** a PowerShell
  `Get-Content | Set-Content` one-liner to rename a translation key
  re-encoded the file through the console code page and turned every
  em-dash into `â€”` — exactly the CLAUDE.md seed-file warning. Caught
  by reading the diff; fixed by rewriting the file. Text transforms on
  UTF-8 files go through tools that never re-encode (Edit/Write), not
  through shell pipes.
- **Widening a return type beats a parallel endpoint:** DefaultAddress
  returning the entry (id/label riding along harmlessly) gave the
  checkout the flag with zero new routes — the consumer strips what it
  does not need, guarded by DisallowUnknownFields on the way back in.

**Questions / to revisit:**
- The checkout still shows its own neighbour checkbox; F5's address
  PICKER will need the per-address flag to swap in as the selection
  changes — wire that when the picker lands.

---

## 2026-08-18 — Phase A3: the wishlist screen (canvas 08)

**Worked on:** `saved_at` on the wishlist read (`domain.WishlistItem`
embedding Product; the DTO embedding productResponse for flat JSON),
`POST /wishlist/add-all` reusing A2's `ReorderResult` contract, the
canvas-08 frontend — `WishlistCard` (saved-ago via
`Intl.RelativeTimeFormat`), worth-total header, add-all with the shared
`ReorderReport` banner, dashed save-more slot, the price-drop-alerts
honest stub in the rail — strings ×3, tests at every layer.

**Learned:**

- **Embedding is the Go answer twice in one feature:** domain
  `WishlistItem{Product; SavedAt}` promotes every Product field (no
  is-a inheritance, just forwarding), and the DTO embeds
  `productResponse` so JSON marshals FLAT — a wishlist row is a product
  card plus one field, not a wrapper the client unwraps.
- **A shared result contract is worth more than a shared endpoint.**
  Add-all is not reorder, but returning the same `{lines: [...]}` shape
  meant zero new client vocabulary: same banner, same issue codes, same
  translations. Design the RESPONSE for reuse even when the requests
  differ.
- **Two queries can beat one parameter.** `saved_at` could have been
  threaded through the shared `productCards` helper — four callers,
  three of which would ignore the new column. A second tiny query in
  the one caller that needs it keeps the helper's signature honest.
- **Absent beats stubbed for per-item controls.** The screen-level
  alerts card can carry a "not wired yet" note; a per-card "Notify me"
  cannot — it would be twenty dead buttons. The deferral pattern
  scales by SURFACE: one honest card, zero fake buttons.
- **`Intl.RelativeTimeFormat` + fake timers:** the platform formats
  "2 weeks ago" in all three languages; the test freezes `Date` (and
  ONLY Date — faking all timers would stall the test's own promises)
  so "14 days before now" is a constant.

**Questions / to revisit:**
- Add-all picks a product's first variant by id, not the cheapest
  in-stock one — revisit if variant counts grow beyond royal jelly's
  three.

---

## 2026-08-18 — Phase A2: the orders screen (canvas 07)

**Worked on:** settled PLAN_ACCOUNT.md's remaining decisions (#2–#8, log
#85–#89) by explicit user confirmation; then A2 end to end — migration
000021 (`order_status_events` + backfill, cycle-tested), event inserts in
both order write paths, events + `has_cold_chain` on the order DTO,
`POST /orders/{id}/reorder` with per-line issue codes, Postman, and the
canvas-07 frontend: `OrderTracker`, filter pills, the featured-order
card, history rows with collapse, the reorder banner, the rail's reorder
card, `#MB-` display numbers, strings ×3. Tests at every layer.

**Learned:**

- **The cheapest event sourcing: keep the state column, add the log.**
  `orders.status` still answers "what is it now?" in one read; the
  append-only events table answers "how and when did it get here?". Full
  event sourcing would DERIVE state from the log; storing both costs one
  insert per transition and keeps every existing query untouched.
- **Record the transition in the transaction that causes it.** The event
  insert lives beside the UPDATE (and CreateOrder's event reuses the
  order row's own timestamp), so history and state cannot disagree —
  the same atomicity instinct as stock decrement inside checkout.
- **A backfill may only assert what it knows.** Old orders got exactly
  one synthetic `pending` event from `created_at`; their later steps
  happened but are unrecoverable, and the tracker shows a dash rather
  than fiction. Honesty is a schema property, not just a UI one.
- **Partial success as a RESULT, not an error.** Reorder returns 200
  with per-line fates ("reduced", "out_of_stock", "unavailable") — codes
  the client translates, the promo_issue contract again. HTTP status
  codes describe the request's fate; the body describes the domain's.
- **Ownership placement is per-method, not per-layer.** GetOrder leaves
  "may you look?" to the handler (admin may); Reorder answers it in the
  store because the check and the cart write must share a transaction.
  The interface comment records WHY the two differ.
- **`aria-pressed` vs tabs; `aria-current="step"`:** filter pills toggle
  a list in place (no panels → not tabs), and a tracker is an `<ol>`
  whose current step carries the spec's exact value for "you are here".

**Questions / to revisit:**
- Old orders' trackers show dashes for pre-021 steps — acceptable
  forever, or worth a one-off manual backfill by the family? (Data
  entry, not code.)
- The status chip's delivered green is the canvas's raw pair
  (#4C7A3D on #EAF2E3, AA-checked) — promote to tokens if a second
  green consumer appears.

---

## 2026-08-18 — Phase A1: the account shell (PLAN_ACCOUNT.md)

**Worked on:** the account canvas (07–10) arrived; wrote PLAN_ACCOUNT.md
(gap audit, 8 decisions, phases A1–A5); decided #1 (nest under
`/account/*`, decision log #84); built A1 — `AccountLayout` (rail +
guard + `<Outlet/>`), nested routes with `LegacyRedirect` for the old
paths, the header `AccountMenu` pill, pages stripped to panes, the old
AccountPage split into rail/AddressesPage/interim SettingsPage, strings
×3, component tests for guard/redirects/menu keyboard.

**Learned:**

- **A layout route is Template Method with the router doing the
  virtual dispatch.** The frame (rail, guard) is written once;
  `<Outlet/>` is the hole; children are chosen by URL, not by a call.
  The guard living in the layout deleted three per-page copies — the
  same de-duplication a base class buys, without inheritance.
- **NavLink over manual `pathname === href`:** active-ness is a PREFIX
  question (`/account/orders/42` should light "My orders"), and NavLink
  answers it and sets `aria-current` from one source. The header's
  manual comparison would have said "nowhere".
- **Three popups, three ARIA patterns, chosen by JOB:** PillSelect is a
  combobox (picks a value, points with `aria-activedescendant`), the
  mobile nav is a disclosure (shows a region, no focus trap), the new
  AccountMenu is a menu (list of commands, arrows move REAL focus —
  roving tabindex). The role dictates the keyboard contract; right role
  + wrong keys is worse than divs.
- **Refs are populated at commit, not at `setState`.** "Open on the
  last item" computed `items.length - 1` before the menu existed —
  length 0, focus lost, caught by the test. The index math had to move
  inside the `requestAnimationFrame` with the focus call: state now,
  DOM later.
- **A count is a thing that arrives.** The rail test asserted the badge
  the instant the pane rendered; the orders query was still in flight.
  `waitFor` is the test-side acknowledgment that queries resolve
  independently.

**Questions / to revisit:**
- Decisions #2–#8 in PLAN_ACCOUNT.md §2 are still open; #3 (status
  history) gates A2 and gets more expensive the longer it waits.
- The interim SettingsPage shows profile facts read-only until A5.

---

## 2026-08-15 — Phase E10: the audit phase, and the end of Era II

**Worked on:** the mobile chrome (nav sheet, filter drawer, sticky
add-to-cart, responsive type); seven CI-blocking axe scans and the fixes
they forced; the 375px and keyboard-only purchase journeys; `usePageMeta`,
JSON-LD, the backend sitemap, robots.txt; Lighthouse CI with budgets; the
k6 re-baseline and the JIT finding; cache headers. Era II's last phase.

**Learned:**

- **An audit you run once decays; a gate compounds.** The phase's whole
  design was turning "audited" into executable statements: axe scans that
  fail the build, a purchase journey that never calls `click()`, Lighthouse
  budgets in CI. The gates paid for themselves immediately — six real
  violations on day one, several of them MINE from earlier phases.
- **Measure contrast against the worst surface a token can sit on.** E1
  measured against `panel`; the hero sits on `page`, which is darker, and
  two tokens quietly failed there for eight phases. Same class of lesson as
  the WCAG large-text exemption: it starts at 18.66px BOLD, not "17px looks
  big enough" — read the spec's numbers, not its vibe.
- **The bottleneck was a compiler, not a query.** The plan predicted the
  facet counts; k6 measured them at 113ms p50 and pointed instead at every
  price read: Postgres was JIT-compiling 49 LLVM functions per query
  (~250ms, never cached) because the effective-prices view's NUMERIC math
  inflated the cost estimate. `jit = off` for the app's pool — one runtime
  parameter — took p95 from 3,090ms to 11.6ms. Predictions are for
  deciding WHERE to measure; only the measurement decides what is true.
- **Deciding what NOT to build is E10 work too.** No image pipeline (there
  are no images yet — tuning srcset against designed placeholders is
  optimizing blind), no catalog cache (k6 says 6ms average; a cache without
  a measured need is an invalidation bug on layaway), no bottom-sheet
  summary (the stacked layout already serves; a fourth disclosure pattern
  for one screen is complexity, not fidelity).
- **Overlay semantics follow coverage, not style**: in-flow disclosure
  (nav sheet — page stays interactive, no focus trap owed) versus dialog
  (filter drawer — covers the page, so Escape/focus-return are owed).
  Naming the rule once beats re-deriving it per overlay.
- **Frameworks hide invalid HTML until something else surfaces it.** The
  nested checkout forms (E7's PromoBox inside E6's form) rendered fine and
  passed every test — a React console warning in the e2e logs was the only
  witness. The `form` attribute exists precisely for "the submit button
  lives outside its form".

**Questions / to revisit (the Phase 11 handoff):**

- Prerendering/SSR for meta that reaches non-rendering crawlers — behind
  hosting, with the image pipeline behind photography.
- The `agentic-browsing` Lighthouse category (new, unasserted) — watch it.
- The k6 SLO could tighten (p95 11.6ms vs the 200ms threshold) once the
  stack runs on the real host rather than a dev machine.

**Era II is complete.** Ten phases (E1–E10 plus E1.5): the design became a
trilingual, dual-currency shop with a real checkout, promotions, accounts,
content, and now the hardening to stand behind it. What remains before
customers is Phase 9's blocked hosting — and photographs.

---

## 2026-08-15 — Phase E9: content without a CMS, consent despite the robots

**Worked on:** migration 000020 (`newsletter_subscribers`, double opt-in);
subscribe/confirm/unsubscribe endpoints with the trilingual confirmation
mail; the markdown pipeline (glob import, `marked`, hand-rolled frontmatter
and `.prose` styles); 27 content files — six pages and three journal posts
in three languages; the journal list and post pages; the emailed-link
landing pages; the footer form gone live; every waiting nav and footer link
wired; the link-resolution e2e journey.

**Learned:**

- **A bundler can be a content pipeline.** `import.meta.glob` with `eager`
  and `?raw` turns a directory of markdown into an object in the bundle —
  "compiled at build time" without any build step to maintain. A missing
  translation becomes a missing KEY, the same failure shape as the message
  catalogues, so the same per-file English fallback covers it. The whole
  CMS is forty lines and a naming convention.
- **Know when a format needs a parser and when it does not.** Markdown got
  a dependency (`marked`) because its grammar is genuinely recursive and a
  homemade parser fails on real documents. Frontmatter did NOT: three
  `key: value` lines between fences is a ten-line loop, and importing a
  YAML engine for it would be the same trap pointed the other way. The
  skill is telling the two cases apart, not a blanket rule.
- **Consent flows are adversarial against robots, not people.** Mail
  scanners prefetch GET links — so the confirm link cannot be a mutating
  GET (the plan's original shape, deliberately abandoned). Some scanners
  execute JavaScript — so the landing page cannot auto-POST on load either.
  The only click a robot never makes is a form submission, which is why the
  button IS the consent, and why a test asserts zero requests fire on load.
- **Not every token is a secret with a fuse.** After three uses of
  raw-token/SHA-256-with-expiry-and-single-use, the newsletter token broke
  the habit on purpose: it is a permanent capability, because the
  unsubscribe link in a year-old email must still work. Recognizing which
  properties of a pattern are essential (hashing at rest) and which were
  contextual (expiry, single use) is what stops a pattern from becoming a
  cargo cult.
- **Lifecycle as timestamps beats lifecycle as enum.** `confirmed_at` +
  `unsubscribed_at` made every rule a one-line SQL predicate — including
  the two subtle ones: a live re-subscriber must get no mail (and keep
  their token), and a returning unsubscriber is a new consent on a fresh
  token. An enum would have stored the conclusion and lost the evidence.
- **Unsanitized HTML can be a correct decision if you write down its
  boundary.** Repo-authored markdown needs no DOMPurify — its authors can
  already commit code. The comment in `Markdown.tsx` states the tripwire
  (any database- or form-sourced content) so the decision cannot silently
  outlive its premise.

**Questions / to revisit:**

- Actually SENDING a newsletter (composing an issue to all live
  subscribers) is deliberately unbuilt — the list is collected with
  consent, the sender is a Phase 11 conversation.
- Native review of ~4,500 words of new Armenian/Russian content copy — the
  legal pages especially.
- If the family ever needs to edit pages without a commit, decision #3's
  markdown migrates to DB-backed pages without URL changes; the journal
  would go first.

---

## 2026-08-15 — Phase E8: accounts, tokens, and the flows that leave the app

**Worked on:** migration 000019 (`wishlist_items`, `password_reset_tokens`,
`oauth_identities`, address labels); the `mail` package with Mailpit in the
dev stack; the full password-reset loop; keep-me-signed-in TTLs; login rate
limiting; the wishlist with save-for-later; the account page's address book;
Google OAuth against a fake and the Apple stub; the two-panel sign-in,
forgot/reset pages, hearts everywhere; the account e2e journey.

**Learned:**

- **One pattern, three tables.** Sessions, reset tokens and (in E9's plan)
  newsletter confirmations are the same design: the client holds a raw
  random value, the database holds its SHA-256. What varies is the policy
  bolted on — sessions expire late, reset tokens expire in an hour and die
  on first use, and consuming one revokes the sessions too. Recognizing a
  pattern means the third use costs a comment, not a design session.
- **Absence of information is information.** Three separate rules exist to
  say nothing: forgot-password answers 204 for strangers and members alike,
  a dead reset token never says WHICH kind of dead it is, and E7's
  "promo_unknown" covers disabled codes. All are the same idea — an error
  channel is an oracle unless you flatten it — and all trace back to
  login's identical-errors rule from Phase 4.
- **OAuth is three redirects and one back-channel call.** Naming the legs
  demystified it: state cookie out (CSRF proof), one-time code back, the
  SERVER swaps code for token (the browser never sees the secret), userinfo
  over our own TLS connection — which is exactly why no JWT signature
  verification is needed: the JWKS dance exists for tokens you did not
  fetch yourself. The subject is the identity; the email is a one-time,
  verified-only linking hint, because providers let people change email.
- **An empty bcrypt hash is a lock with no key.** OAuth-born accounts store
  `password_hash = ''` and bcrypt refuses to match anything against it —
  password login fails closed with zero special-case code, and
  forgot-password doubles as "add a password to my Google account". The
  cheapest possible design fell out of understanding the library instead of
  adding a nullable column.
- **The dev sink should be the production path.** Mailpit speaks real SMTP,
  and building against it (not a mock) is what surfaced RFC 2047: an
  unencoded Armenian subject line arrives as mojibake. A `t.Log`-style
  fake mailer would have shipped that bug to the first real relay.
- **Rate limiting is a keying problem more than an algorithm problem.**
  Fixed-window vs token bucket mattered far less than (IP, email) as the
  key — either half alone is a lockout attack or a botnet pass — and than
  running the check BEFORE bcrypt, so guessing cannot spend the shop's own
  hashing time.
- **A grain change can be a feature.** The cart line (variant × qty) becomes
  a wishlist row (product) in one `DELETE … RETURNING` transaction — the
  transfer drops precision on purpose, because later-you wants to remember
  the jar, not the Tuesday's quantity.

**Questions / to revisit:**

- Going live with Google needs the OAuth client created in the console and
  its redirect URI updated when Phase 9 lands a real domain.
- The limiter is per-process; if the compose stack ever runs two API
  replicas, it moves to storage (the caveat is written at the type).
- The account page could later let the checkout PICK among saved addresses
  (`address_id`); today it prefills the default only — backlog, noted in
  the plan.
- Native review of the new Armenian/Russian copy (auth screens + the two
  email templates) — the reset email especially, since it lands in
  strangers' inboxes.

---

## 2026-08-15 — Phase E7: one calculator, and locks that make promises

**Worked on:** migration 000018 (`promo_codes`, per-market
`promo_code_values`, `promo_redemptions` with its unique index,
`cart_promos`, the order's discount split); `domain.Price` as the one pure
calculator (deleting `ComputeTotals` and `QuoteCart`); the hive club derived
from order history instead of stored; `POST /checkout/preview`,
`POST|DELETE /cart/promo`, hive standing on `/auth/me`; the redemption race
test; the designed cart page with the honey banner, progress bar, upsell CTA
and promo box; discount lines on summary and receipt; the member badge.

**Learned:**

- **A pure function is the load-bearing wall of pricing.** `domain.Price`
  takes plain values and returns the whole breakdown — the C++ instinct is
  `constexpr`: no I/O, no hidden clock (`now` is a parameter precisely so a
  test can hold time still at an expiry boundary). Cart, preview and the
  checkout transaction call the same function with differently-sourced
  inputs, so "every screen agrees to the dram" is a property of the design,
  and the table test gets to pin nine interacting-rule cases without a
  database.
- **Two kinds of impossibility, and when each applies.** Once-per-customer
  is a UNIQUE index — a fact of the storage, like a `static_assert`, immune
  to check-then-insert races by construction. The global cap is a COUNT, and
  a count cannot be an index, so it is enforced the way stock is: a `FOR
  UPDATE` lock on the promo row and a count taken under it. Knowing which
  tool fits which invariant is the actual lesson; the race test (ten
  checkouts, one code, one winner, nine clean refusals) is its proof.
- **Every new lock re-opens the deadlock proof.** E2 taught it with
  `sales_count`; E7 recites it: user row → cart variants (ascending) →
  promo row → products (ascending), every transaction in the same order.
  The user-row lock was not in the plan — it exists because "how many orders
  does this customer have" became money (the first-delivery perk), and two
  parallel checkouts by one customer could both read zero.
- **Derive what is derivable.** The design's own copy defines the hive club
  as having an account, so membership is `count(non-cancelled orders)` — no
  tier column, no second copy to drift (E5's `price_minor` lesson, avoided
  in advance this time). Corollary: the perks needed no admin UI, no
  enrollment flow, and cancelling your first order honestly makes your next
  one "first" again.
- **A discount changed who may answer "what does delivery cost".** The cart
  response lost its shipping and total: they now depend on the CUSTOMER and
  the code, so a contents-only quote was E6's "Total" lie one phase later.
  Removing fields from a response is also a contract change — cart tests,
  Postman and the frontend moved in the same commit, which is what rule #15
  is for.
- **Validity is a moment, not a property.** An applied code is one row of
  cart state; whether it WORKS is re-judged on every read and once more
  under lock at charge time. The three verdicts have three audiences: apply
  answers the form field, preview names the issue beside the code, checkout
  refuses with 409 — because silently repricing an approved total is worse
  than asking the customer to look again.
- **Error text can be an oracle.** "promo_unknown" deliberately covers
  disabled and not-yet-started codes: distinguishing them would let anyone
  enumerate which codes exist before their campaign starts — the 404-not-403
  reasoning, wearing a promo box.
- **VAT follows the money that moves.** With discounts real, the contained
  tax is carved from `subtotal − discount`: the discounted price IS the
  price, and its receipt line must contain the tax of what was actually
  paid.

**Questions / to revisit:**

- Promo codes have no admin CRUD — the family edits SQL (or the seed) until
  a phase needs the form. Fine for three codes; revisit when it is not.
- The upsell suggests the cheapest gap-closing product; a smarter pick
  (benefit overlap with the basket, like E3's related fallback) is a
  one-query change if the banner earns it.
- Percent promos and the member 8% stack additively on the shelf subtotal.
  If the family ever wants exclusive codes ("not combinable with member
  pricing"), that is a `stackable` boolean on `promo_codes` and one branch
  in `Price` — noted so the conversation starts from the right place.

---

## 2026-08-14 — Phase E6: the server owns every number

**Worked on:** migration 000017 (`addresses`, order snapshot columns, the
five-figure money breakdown with its balance CHECK, `payment_method`/
`payment_status`, per-currency `shipping_rates`); `POST /orders` with a real
body; `GET /orders/{id}`; the cart's shipping quote; the designed checkout
screen with its own chrome, hand-rolled validation and the shared
`OrderSummary`; the confirmation page; the Playwright journey extended
through an address.

**Learned:**

- **A snapshot is a design pattern, and this was its third application.**
  Prices froze in Phase 5, the currency in E5, the address now — same
  sentence every time: an order is a closed record, and nothing the customer
  can later edit may reach into it. The tell that it is a pattern and not a
  trick: the address table and the snapshot columns hold the same seven
  fields and there is deliberately NO foreign key between them. The test
  edits the address book after checkout and asserts the order did not move.
- **A CHECK constraint is the database's assert().** `subtotal + shipping −
  discount = total` is enforced on every row, forever, including rows written
  by a future bug or by someone in psql at midnight. It caught its first
  victim the day it landed — a hand-written test fixture inserting
  `total_minor = 1000` over defaulted zeros. That is the constraint working,
  not the constraint being annoying.
- **Contained VAT is division by 120, not multiplication by 20%.** "Prices
  include VAT" means the shelf price already holds the tax, so the invoice
  figure is `subtotal × rate / (100 + rate)` — a 120-dram subtotal contains
  20 of tax, where the naive `× 20%` says 24 and overstates by a sixth.
  Integer arithmetic, round-half-up, one function owning the rounding so
  every invoice line agrees.
- **"The client never sends money" has a stronger form than ignoring.** The
  request struct simply has no money field, and `DisallowUnknownFields`
  turns a body that smuggles `total_minor` into a 400 before any handler
  code runs. Refused beats ignored: an ignored field lets the client believe
  it worked. The same reasoning keeps card numbers out of the API entirely —
  a stub that stores card data buys PCI scope for nothing.
- **Method and status are different facts.** A bank transfer is `confirmed`
  before it is `paid`; a cash order is `delivered` at the moment it stops
  being `unpaid`. Folding payment into the order state machine would have
  encoded a false dependency; two columns encode the truth.
- **Fees are shelf prices too.** `shipping_rates` is keyed (method,
  currency) with no conversion fallback — E5's argument applied to delivery:
  the family sets 1,900 ֏, not $4-times-a-rate. And the free-shipping
  threshold waives only the BASE; the mock's own cart charges chilled
  shipping past $70, because the cold box costs real money either way. Read
  §1.4 closely enough and the design is a requirements document.
- **The quote and the charge must be one arithmetic.** `QuoteCart` (cart
  page, checkout sidebar) and `ComputeTotals` (the transaction) share
  `ShippingFor`; an integration test places an order and fails if the number
  the customer read differs from the number charged. Two implementations of
  money arithmetic is how the "but the cart said…" ticket is born.
- **404 and 403 trade places when the resource is private.** E4 gave a
  non-purchaser 403 — the product is public, only the action was denied.
  Someone else's ORDER is 404: a 403 would confirm to an id-enumerator that
  the order exists and is somebody's, which is the very fact being fished
  for. The pair is now the project's rule of thumb.
- **Validation can mirror across the wire.** The client checks presence with
  the server's own field keys (`address.postal_code`), so local errors and
  server errors land on the same inputs through one rendering path; the
  richer rules (cash-is-AMD-only) come only from the server, which is the
  authority anyway. No form library needed yet — the plan asked for the
  decision to be noted, and the note lives on the CheckoutPage doc comment.
- **A shared SQL constant can hide a query that only breaks in its variant
  shape.** `orderColumns` served four single-table reads perfectly and broke
  the fifth — the admin listing JOINs `users`, whose own `id` made every
  bare column ambiguous (42702), and /admin/orders 500ed in the running
  shop. Aliasing the *other* table does not fix ambiguity (an alias renames
  it; its columns stay in the namespace) — qualifying the shared columns
  does, and costs nothing in the single-table queries. The suite missed it
  for a nameable reason: handler tests run on the fake store, which cannot
  mis-parse SQL, and no integration test called `ListAllOrders`. Fourth
  phase running where the defect that mattered surfaced only in the running
  app — but this one's lesson is sharper: every store method with its OWN
  SQL shape needs its own integration test, however thin.
- **Testing Library normalizes the DOM's text but not your matcher.** The
  price's non-breaking space collapses to a plain space in the element's
  normalized text, so `getByText('15,300 ֏')` finds nothing while
  `getByText('15,300 ֏')` (plain space) matches. An hour of "but the string
  IS in the innerHTML" went into that sentence.

**Questions / to revisit:**

- The E7 discount slots are already plumbed (`discount_minor` in the CHECK,
  the parameter in `ComputeTotals`, the row in the receipt) but always zero.
  E7's pure `domain.Price` calculator should REPLACE the inline arithmetic in
  `CreateOrder`, not sit beside it — one calculator for every screen is that
  phase's own headline.
- `GET /account/address` returns one default. When E8 builds the account
  page, the book becomes a list (`is_default` is already modelled); the
  checkout then grows an address picker over `address_id`.
- The step indicator marks steps 1–2 together on the single checkout page.
  If a future phase splits the page into real steps, the indicator's state
  model is already there (`step: 1 | 3`).
- Order emails ("your order is in") are conspicuously absent — E9's
  newsletter infrastructure is probably where mail enters the project.

---

## 2026-08-11 — Phase E5: money is harder than a multiplication

**Worked on:** migration 000016 (`currencies`, `variant_prices`, `fx_rates`,
the `variant_effective_prices` view, `orders.currency`/`fx_rate_used`, and the
removal of `product_variants.price_minor`); currency negotiation at the edge;
per-market catalog filtering, sorting and facet bounds; dual prices on the
card, the buy box and the cart; the footer's "USD / AMD" switcher; the admin
editor's price box per market.

**Learned:**

- **A price is not a property of a product.** It is a property of a
  *(product, market)* pair. Every awkward thing about the old schema
  dissolved once that was taken literally, and everything the phase built —
  the join table, the view, the map in the JSON — is one sentence of
  consequence.
- **Per-market prices, not live conversion.** A shelf price is a business
  decision: a shop picks a round figure and holds it. Conversion would move
  the price tag between two page loads and print 6,743 ֏ where a human would
  write 6,700. The rate still earns its table — as the *fallback* for a
  market nobody has priced yet, and as the record that keeps an old order
  reportable next year at the rate that was true then.
- **`price_minor / 100` is a bug, not a convention.** The scale of a minor
  unit belongs to the currency. USD has two decimals; a dram has none in
  circulation, so its minor unit IS the dram. Every `/100` in the codebase
  was a hidden assumption that there was only ever one currency, and the
  compiler could not see a single one of them.
- **Summing and converting do not commute.** Convert a total and you round
  once; total the conversions and you round per line — and three lines that
  each round up leave a total that disagrees with the numbers the customer
  just added up on screen. Per-market integer prices make the disagreement
  impossible rather than small. The domain test picks fixture prices that are
  deliberately *not* a fixed multiple, and fails if they ever become one,
  because a test where both answers agree proves nothing.
- **Currency is not a display concern.** The price slider's ends, the
  `price_asc` ordering and `min_price`/`max_price` are all denominated in it,
  so the *cheapest product can genuinely differ between markets*. Treating it
  as formatting would have produced a correctly-shaped answer to the wrong
  question, silently — which is the same failure mode as E1.5's missing
  `?lang=`.
- **Degrade on reads, refuse on charges.** A card with no dram price shows
  one line instead of two; `CreateOrder` returns `ErrPriceUnavailable` in the
  same situation. The asymmetry is the rule: the alternative to failing at
  checkout is billing someone zero.
- **Define it once, in SQL.** Seven callers ask "what does this variant cost
  in that currency?". `variant_effective_prices` is a plain view, so Postgres
  inlines it and pushes `WHERE currency = $1` down into it — the same instinct
  as E2's shared Go constants, one layer lower, where the database can hold
  the definition.
- **`ON currencies ((TRUE)) WHERE is_base`** — a unique index on a *constant*
  over a filtered subset means "at most one row can have this flag". The
  singleton form of E3's one-primary-image index.
- **A decimal in JSON should be a string.** `fx_rate_used` is
  `NUMERIC(18,8)`; `JSON.parse` turns every JSON number into a double. Sending
  the digits as text is the only way the exact value survives the trip.
- **When you must duplicate a set across layers, make the duplication
  testable.** Go needs the currency codes (to reject `?currency=ZZZ` without a
  query); SQL needs the properties (that is where rounding happens). E1.5 met
  the same problem for locales and wrote a comment asking future readers to
  keep three places in sync. A comment is a wish. `TestCurrenciesMatchTheDatabase`
  is the version that fails a build.
- **Language and currency are not the same shape of problem.** `/hy/shop` is
  a different *document* — different `<html lang>`, separately shareable,
  separately indexable — so the locale belongs in the path. A currency is a
  lens on the same document, so it belongs in storage. It also needs a cookie,
  because the server is the one that decides what a checkout charges.
- **`Intl.NumberFormat` knows too much.** With `style: 'currency'` it takes
  symbol placement from the *display locale*, so 6,700 drams renders "֏6,700"
  for an English reader and "6 700 ֏" for an Armenian one — a price tag that
  changes shape with the site language. Intl still does the hard part
  (grouping, decimal places) against a pinned locale; the symbol is placed
  from the currency's own row.
- **"from {{price}}" is a suffix in Armenian** (`{{price}}-ից`). The `Price`
  component takes a *callback* rather than a prefix string for exactly that
  reason — the message decides where the word goes, not the component.
- **Piping a file through PowerShell re-encodes it.** `Get-Content seed.sql |
  … psql` runs the stream through the console code page, and non-ASCII either
  double-encodes (`4 Ã— 100 g`) or is destroyed outright (46 Armenian
  characters became 46 `?`). Nothing errors — the result is valid UTF-8, just
  wrong. `docker compose cp` moves raw bytes and has no encoding step to get
  wrong. Found by *looking at a rendered page*, not by a test, which is now
  three phases running.

**Questions / to revisit:**

- The FX rate is a bootstrap row in the migration. A real shop wants a daily
  feed writing a new `as_of` — trivial to add, and worth doing before the
  fallback path prices anything a customer actually buys.
- `rounding_step` only applies to *converted* prices right now. If E7's promo
  discounts land as percentages, the same rounding question reappears for
  computed amounts and the answer should come from the same column.
- Nothing yet reads `variant_effective_prices.is_converted`. The admin screen
  is the natural consumer: an editor ought to see which figures the shop chose
  and which the exchange rate chose.
- `sales_count` is currency-blind — one counter across both markets. Fine for
  ranking; wrong the moment anyone wants revenue per market, which needs the
  order snapshots and `fx_rate_used` rather than a counter.

---

## 2026-08-11 — Phase E4: keeping a denormalized aggregate honest

**Worked on:** migration 000015 (`reviews` with a status workflow and a
UNIQUE per person per product; `products.rating_avg`/`rating_count`);
verified-purchase enforcement; the moderation queue; `sort=rating`; an
accessible `Stars` used by the card, the detail and every review row; the
Reviews tab the design draws and E3 deliberately left empty.

**Learned:**

- **Recompute, don't nudge.** The tempting version of a stored average keeps
  a running total and adjusts it by each review's delta. It is cheaper and it
  drifts — and worse, it is *order-dependent*: publish, reject, re-publish
  has to land back on the same number, which incremental arithmetic does not
  guarantee. Reading one product's reviews and recomputing is bounded, exact,
  and idempotent. The test walks that whole lifecycle for exactly this reason.
- **Why a stored average and not `sum` + `count`.** The pair is exact by
  construction and updates incrementally — and cannot be indexed for
  `ORDER BY rating_avg`, which is the only reason to denormalize at all.
  Knowing *why the obvious better idea is wrong here* is the actual lesson.
- **`avg()` over zero rows is NULL, not 0.** Reject a product's last review
  and the `NOT NULL` column rejects the write unless you `coalesce`. SQL's
  "no rows" and "zero" are different answers to different questions.
- **A default value can be a security control.** `status` defaults to
  `pending`, so forgetting to moderate fails CLOSED: the worst outcome of a
  bug is an unpublished review, not an unmoderated one on the storefront.
  The public endpoint pins the status server-side for the same reason —
  `?status=pending` must not be a thing a URL can ask for.
- **A constraint beats a check under concurrency.** "Have you already
  reviewed this?" asked in application code passes for *both* of two
  simultaneous submissions. `UNIQUE (product_id, user_id)` cannot.
- **403 and 404 answer different questions.** A non-purchaser gets 403: the
  product exists and we know who is asking; what is missing is standing. A
  404 would tell the client the product had vanished.
- **`can_review` is a hint, not a permission.** It exists so the UI does not
  reimplement the rule and guess — and the store checks the rule again,
  because anyone can POST.
- **Fractions and floating point, again.** `(4.67 / 5) * 100` is
  `93.39999999999999`, and that whole string was going into a style
  attribute on every card. Same family as the money rule; caught by a test
  that asserted the exact width.
- **A partial fill beats half-star rounding.** Drawing five outlines and
  clipping a filled layer to the exact percentage means 4.67 renders as 4.67
  — no rounding, no per-star branching, and any precision the backend picks
  renders correctly.

**The decision the plan left to me, and why it went the boring way.** The
plan said "Most loved" could now mean sales or rating — pick one. Rating is
the more literal reading and the wrong answer: an average over few reviews is
violently unstable, so as the *default* sort one five-star review would
outrank a jar that has sold 148 times, and the home page would reshuffle
every time anyone submitted anything. Ranking honestly by stars needs a
Bayesian prior — weight each average toward the catalog mean by how few
ratings it has — which is real work a six-product shop cannot justify. So
there are two sorts, each meaning exactly what it says, and the cheap half of
the prior (tie-break by `rating_count`) is in the ORDER BY. The choice is
pinned by a test, because it lives in a constant and would otherwise look
like an accident.

**A smaller thing worth keeping.** An orphaned `api.exe` from earlier in the
session was still holding :8080, so the browser verification would have
tested pre-E4 code against post-E4 expectations. The harness reported its
task as dead; the port disagreed. Checking the port rather than the task
status is what caught it — the same lesson as before, arriving unprompted.

**Questions / to revisit:**

- Reviews are moderated by hand. At what volume does that stop scaling, and
  is the first automation a spam heuristic or just "auto-publish 4★+ from
  verified purchasers"?
- `rating_avg` is recomputed synchronously inside the moderation transaction.
  Fine at this size; at a million reviews the recompute is the slow part of
  publishing. Where would that move — a trigger, a queue, a materialised view?
- The review form is shown only when `can_review`. Someone who has bought the
  product but is signed out sees nothing explaining why. Worth a "sign in to
  review" prompt in E8, when the account area is built?

---

## 2026-08-10 — Phase E3: modelling editorial content, and two ARIA patterns

**Worked on:** migrations 000011–000014 (`product_images` + alt translations
with a partial unique index; `product_highlights` / `product_usage_cards`
keyed by locale; product metadata split invariant/translatable;
`product_related`); detail-only store reads; `GET /products/{slug}/related`
with a computed fallback; admin endpoints for gallery, copy and curation; the
seeded editorial content; the rebuilt product page with a keyboard-navigable
gallery and hash-linkable tabs; the admin's content editor.

**Learned:**

- **A "translation table" is not one shape.** Decision #6 splits
  locale-invariant fields from prose. For a highlight bullet there IS no
  invariant field, so the split degenerates into a parent row holding only a
  `sort_order` — the same principle, applied honestly, produces a different
  table. Images went the other way for the same reason.
- **A PARTIAL unique index is "unique among SOME rows".** `UNIQUE (product_id,
  is_primary)` would forbid two non-primary images; `UNIQUE (product_id) WHERE
  is_primary` forbids two heroes and nothing else. Postgres has no
  constraint syntax for it — the index *is* the constraint.
- **A constraint changes the code that writes to it.** Because the index
  rejects the intermediate state, "set a new hero" has to clear the old flag
  first, in the same transaction. Verified by writing directly to the table
  in a test and asserting the database says no.
- **Fallback has a UNIT, and picking the wrong one interleaves languages.**
  Names fall back per field; bullet lists fall back per LIST, because a
  per-row fallback would put an English bullet in the middle of an Armenian
  panel. That choice follows directly from the rows being keyed by locale.
- **The ARIA tabs pattern is one tab stop, not N.** Roving `tabIndex`
  (`0` on the selected, `-1` on the rest) is what stops a five-image gallery
  costing a keyboard user five presses. Selection follows focus, and focus
  has to be moved imperatively — React state repaints the highlight and
  leaves the browser focused on the old element.
- **A fragment identifier means "a position within this document"**, which is
  exactly what a tab is — so the tab belongs in the hash, not a query param,
  and `replace: true` keeps three tab clicks from becoming three history
  entries.
- **A plan's rule can be dead on arrival against real data.** "Related =
  same category by popularity" is the standard rule and returns nothing in a
  catalog with one product per category. Shared benefits is both what works
  and what the panel actually claims.

**The recurring lesson, in a new costume.** E2's was "a green suite is not a
working app". E3's is narrower and sharper: **an admin tool has to know the
difference between what it stores and what it computes.** The related-products
picker read the storefront's endpoint, which answers "what should this panel
show" — curated list *or* computed fallback. Pre-filled from that, saving
would silently freeze a dynamic panel into a static one; left empty (as it
first was), one click of Save would wipe an existing curation. Neither
failure produces an error. The fix was a second, narrower question the API
can be asked — `?curated=true` — and it only surfaced because the editor was
opened in a browser against a product that was actually curated.

**Questions / to revisit:**

- The editor reads through the PUBLIC product endpoint, one locale at a time.
  That keeps the admin seeing what a shopper sees, fallbacks included, at the
  cost of a request per language tab. If the catalog grows, is an
  admin-shaped "every language at once" read worth the second resolution path
  it would create?
- `products.image_url` still exists and is still what the shop grid reads,
  even though the gallery now owns the images. Migration 000015 drops it —
  which read paths have to move first?
- The design's ★★★★★ and "Reviews (64)" tab are deliberately absent until E4.
  Does the meta row look unfinished without them, or better?

---

## 2026-08-10 — Phase E2: faceted shop, home page, and a bug only running found

**Worked on:** migrations 000008–000010 (benefit taxonomy + join table +
translations; `products.badge`/`badge_tone`; denormalized `sales_count` with a
backfill); `ProductFilter` extended with benefits, a price band and a sort
whitelist; `GET /catalog/facets` answering the whole sidebar in one round
trip; `sales_count` maintained inside the checkout transaction; seed rewritten
to the design's six hive products in three languages; `ShopPage` with
URL-driven filters, `HomePage`, redesigned `ProductCard`, `PriceRange` dual
slider, header search overlay; Postman gains a "Faceted catalog" folder.

**Learned:**

- **Many-to-many needs a table; one-to-many needs a column.** A product has
  one category (`category_id`, an FK) and any number of benefits
  (`product_benefits`, PK on the pair). The composite PK is what makes the
  relationship a *set* — no amount of double-clicking can make one product
  count twice in a facet total.
- **A composite index only helps queries that constrain its LEADING column.**
  The PK `(product_id, benefit_id)` answers "which benefits does this product
  have" but not "which products have this benefit", so the facet query needs
  the mirror index. Same rule as ordering fields in a C++ struct for lookup,
  except the database will silently do a sequential scan instead of telling
  you.
- **`count(*) FILTER (WHERE …)` is a per-aggregate WHERE.** Several
  differently-filtered aggregates share one scan, which is what lets one
  LATERAL subquery return a product's min price, max price and
  "how many variants are inside the requested band" together.
- **`LEFT JOIN` + `count(column)` ≠ `count(*)`.** On an unmatched row the
  joined column is NULL and `count(col)` ignores it, while `count(*)` counts
  the row itself and would report 1 for every empty category. The difference
  is the whole reason zero-count facets can be rendered at all.
- **`ORDER BY` cannot be a bound parameter.** Postgres plans the sort at parse
  time, so `ORDER BY $1` sorts by the constant string `$1`. That single fact
  is why the sort whitelist is a security boundary and lives in `domain`.
- **The rule against concatenating SQL is about user input, not about `+`.**
  Sharing the WHERE clause between the list, count and facet queries as Go
  constants is safe — the string is fixed before `main` runs, like a
  `constexpr` — and it removes the "these two must stay identical" comment
  that was the actual hazard.
- **Denormalizing is a trade with a named cost.** `sales_count` buys a cheap
  sort and pays with derived data that can drift; it is worth it only because
  exactly one write path touches it and that path already holds the locks.
- **Deadlocks come from lock ORDER, not lock count.** Adding a second
  `UPDATE` to checkout meant products could be locked in cart order; two
  carts holding the same two products in opposite orders would deadlock. Fix
  is the same rule the variant lock already used — sort the ids ascending.
  Go randomises map iteration order deliberately, so `slices.Sort` is not
  tidiness here, it is the fix.
- **Faceted search has one governing rule**: a facet group's own filter must
  not narrow its own counts. Everything else about the CTE follows from it.
- **The URL is a place to put state.** Filters in `useState` would have
  broken the back button, shared links, reload and open-in-new-tab — and
  would have passed every "does clicking work" test while doing so.
- **A percentage height resolves against the parent's HEIGHT.** `h-full`
  inside a container that only has `min-height` collapses; an aspect ratio
  derives the height from the width instead. Found by looking at a
  screenshot, not by typechecking.

**The one that matters most: a passing test suite is not a working app.**
E1.5 finished with 43 green tests, a Postman collection proving the API
answers in three languages, and a `Done when` that said the shell "reads
correctly in all three languages". Opening `/hy/shop` in a browser showed an
Armenian header wrapped around an entirely English catalog — the frontend had
never sent `?lang=`, a cookie, or `Accept-Language` to anything. Nothing
failed, because the backend's fallback chain returns perfectly valid English.
Two smaller versions of the same shape turned up beside it: `GetCart` had no
locale at all, and the footer's link columns were hardcoded English literals.
The lesson is not "write more tests" — it is that tests assert what you
thought to assert, and *running the thing* is a different question. The fix
now has a test that asserts on the request URL, which is the thing that was
actually wrong.

**Questions / to revisit:**

- Facet counts are recomputed on every filter change. Six products makes that
  free; at a few thousand it is the page's cost centre. Where does caching
  belong — HTTP headers, a materialised view, or the client's query cache?
- `sales_count` is not decremented on cancellation, on purpose. If the shop
  ever wants "most loved" to mean *kept*, that becomes a second write path
  and the counter needs the same care twice.
- The card shows a benefit from the taxonomy where the mock wrote a
  per-product phrase. If E3 adds editorial fields anyway, is a `tagline`
  worth it, or is one vocabulary better than two?

---

## 2026-08-05 — Phase E1.5: three languages, front to back

**Worked on:** i18next + react-i18next with the URL as the only source of
locale truth; `/hy` and `/ru` route prefixes (English unprefixed); Noto Sans
Armenian/Cyrillic fallback; migration 000007 (`product_translations`,
`category_translations`) with a per-locale generated tsvector; locale
negotiation middleware; translated reads with a three-level fallback;
validation codes replacing English prose; admin write path for translations;
Postman Localization folder.

**Learned:**
- **Postgres volatility classes.** `IMMUTABLE` / `STABLE` / `VOLATILE` are a
  promise about determinism. A `GENERATED … STORED` column *requires*
  immutable, because the value is computed once and written to disk — if the
  function could later answer differently, the stored value silently becomes
  a lie. `to_tsvector('english', x)` qualifies; `to_tsvector(locale::regconfig, x)`
  does not, because the cast reads the system catalog. A `CASE` over literal
  config names does. **C++:** `constexpr` vs `const` vs an ordinary function
  reading a global — a generated column is a `constexpr` context.
- **All three languages get real stemming.** Postgres ships 29 text search
  configurations including `armenian`; `SELECT cfgname FROM pg_ts_config`
  proved it before any code was written. Russian normalises ё→е, so "мед"
  finds "мёд".
- **`LEFT JOIN` + `COALESCE` is a declarative fallback chain.** Inner join
  drops unmatched rows; left join keeps them and fills NULL — join twice at
  different locales and `COALESCE` picks the first that exists. **C++:**
  chained `optional::value_or`, evaluated set-at-a-time.
- **A fallback chain must be complete.** Coalescing text three levels but the
  tsvector only two silently removed every untranslated product from
  full-text search. An existing test caught it — 2 results became 1.
- **CSS resolves `font-family` per character, not per element.** So appending
  Noto to the stack beats `:lang()` overrides: an Armenian name inside an
  English page just works. `unicode-range` also gates the download — English
  visitors fetch neither font. **C++:** overload resolution picking per
  argument, not per call site.
- **`context.WithValue` needs an unexported key type.** `type ctxKey struct{}`
  cannot be named by another package, so collision is impossible by
  construction rather than convention; zero-size, so free. **C++:** a private
  tag type, or a type in an anonymous namespace.
- **Accept-Language is q-values, not order.** `en;q=0.3,hy;q=0.9` means
  Armenian. Hand-parsed in ~30 lines rather than taking
  `golang.org/x/text/language`.
- **Negotiation must never fail.** An unknown tag or malformed `q` falls
  through to the next source. A shop that refuses to render because a header
  was odd is worse than one that renders in English.
- **CLDR plural categories.** Russian picks one/few/many from the last digit
  *and* the tens: 21 товар, 22 товара, 25 товаров. No `count === 1 ? a : b`
  expresses that — the concrete reason this project accepted an i18n
  dependency.
- **Error prose is part of the API contract.** Returning English sentences
  hardcoded one language into every client. Codes fixed it; the frontend had
  to change in the same commit, because all three forms printed
  `fields[x]` raw.
- **`ON CONFLICT … DO UPDATE`** is atomic write-whatever-the-current-state,
  with no window where the row is absent, and lets create and update share one
  path. `EXCLUDED` is the would-be-inserted row. **C++:**
  `map::insert_or_assign` vs erase-then-insert.
- **Transactions are about invariants, not statement counts.** `CreateCategory`
  needed one because "a category has text in at least English" is an
  invariant — and a half-written state would have *read back as fine* through
  the fallback.
- **Go generics that never inspect `T`.** `parseLocaleMap[T any]` re-keys a
  map for both `string` and a struct; no constraint needed. **C++:** a
  pass-through template, except Go compiles one shared implementation rather
  than one instantiation per type.

**Questions / to revisit:**
- Armenian and Russian copy is machine-assisted and wants a native speaker's
  eye — the apiary vocabulary especially (propolis, royal jelly, bee venom).
- Untranslated products match against an English-stemmed tsvector, so
  non-English full-text is weak for them; trigram still finds them. Revisit if
  the catalogue grows.
- `COALESCE(t.name, en.name, p.name)` cannot use the trigram index. Fine at
  six products; E10's k6 re-baseline should confirm.
- Variant labels ("500 g jar") are translatable text and are *not* covered —
  decide in E3 whether labels become pure measurements.
- `i18next-browser-languagedetector` is installed but unused; drop it if
  nothing needs it.

## 2026-08-04 — Phase E1: design system foundations

**Worked on:** Tailwind v4 `@theme` token layer, WCAG contrast corrections,
self-hosted Poppins/Karla, eleven UI primitives + `Field` + `cx`, a global
`:focus-visible` ring, and eight inline icon components.

**Learned:**
- **Tailwind v4 is CSS-first.** `@theme` declares tokens that become both
  custom properties and utilities: `--color-panel` generates `bg-panel`,
  `text-panel`, `border-panel`. **C++:** a single `constants.h` replacing
  magic numbers — except CSS custom properties resolve at *runtime* in the
  browser, closer to a global read through a pointer than to a compile-time
  substitution.
- **WCAG contrast is arithmetic, and the design failed it.** Relative
  luminance → ratio. The mock's orange measures 2.9:1 as a button fill and
  2.7:1 as text, both under 4.5:1; its muted browns fail at body sizes on
  *both* the light and dark surfaces. Fixing at token-definition time is much
  cheaper than after components consume them.
- **Fix contrast where the value is defined, not where it is used.** Baking
  `#e4761f` into `Button` would have meant repainting every screen in E10.
- **Subset your fonts.** `@fontsource/poppins/400.css` pulls every subset
  Google publishes — ~450 kB of unused Devanagari. Import
  `latin-400.css` instead.
- **Tailwind variants compile to real selectors.** `peer-checked:x` becomes
  `.peer:checked ~ .x` — a *sibling* combinator, so a nested element can never
  match. My first `Checkbox` nested the tick and it would have been invisible
  forever. When an abstraction misbehaves, expand it to the CSS it generates.
- **Types can enforce accessibility.** `IconButton`'s `label` prop is
  required, so `tsc` refuses an unnamed icon button — the compiler doing what
  a code review would otherwise have to catch.
- **`currentColor` makes icons free.** Inline SVG icons inherit whatever text
  colour the token system already applied, so no per-icon wiring — and they
  tree-shake, unlike a sprite.
- **Assertions must be able to fail.** The Postman validation test asserted
  the `fields` keys merely *existed*, which passed both before and after the
  contract changed. A test that cannot fail is not protecting anything.

**Questions / to revisit:**
- Of the eleven primitives, `Select`, `Checkbox` and `Breadcrumbs` have no
  consumer until E3–E6 — speculative work; demand-driven would have been
  defensible.
- The whole palette needs an axe re-verification in E10; the ratios here were
  computed by hand.

## 2026-07-31 — Search v2: trigram prefix + typo tolerance

**Worked on:** migration 000006 (`pg_trgm` extension + trigram GIN on name); three-door search predicate — FTS (raw query) OR name-substring (ILIKE) OR fuzzy (`word_similarity > 0.35`), hybrid ranking (ts_rank + similarity); `escapeLike` (user's `%`/`_` are literal); `fuzzyQuery` stripping websearch operators from the trigram doors; 4 new integration subtests (prefix, typo, mid-word, wildcard-literal).
**Learned:**
- Trigrams: text → 3-char fragments; overlap = similarity. Gives substring + typo matching and is language-blind (works for Armenian names where stemming can't).
- A trigram GIN index accelerates ILIKE '%…%' — the classic "can't index a leading-wildcard LIKE" rule has this exception.
- **Query-language leakage bug (caught by tests):** the FTS operator `-tea` reached the trigram doors as literal text and matched "Herbal Tea" — when one input feeds engines with different syntaxes, sanitize per engine.
- Guard empty fallback inputs: ILIKE '%%' matches everything.
- Layered search = layered ranking: sum the signals so exact beats fuzzy.
**Questions / to revisit:**
- Multilingual FTS configs if descriptions go Armenian/Russian; similarity threshold may need tuning with a real catalog.

## 2026-07-31 — Product search: Postgres full-text + debounced UI

**Worked on:** migration 000005 — GENERATED tsvector column (weighted: name=A, description=B) + GIN index; `websearch_to_tsquery` in ListProducts with rank ordering when searching (CASE in ORDER BY, one query for both modes); `q` param through public+admin endpoints; `useDebouncedValue` hook (300ms) with fake-timer Vitest test; search box with live result count on the catalog.
**Learned:**
- FTS pipeline: text → to_tsvector (lexemes, stemmed by language config) → @@ match against tsquery → ts_rank for ordering; GENERATED column means the DB keeps the index source in sync — application can't forget.
- GIN = inverted index (word → rows), the tsvector workhorse.
- websearch_to_tsquery accepts raw human input safely — quotes, OR, -exclusion — no parsing on our side.
- setweight lets structure (name vs description) influence ranking.
- Debouncing: input state updates instantly, the derived query value trails typing by 300ms — cancel-previous-timer in useEffect cleanup IS the mechanism; tested with vi.useFakeTimers.
**Questions / to revisit:**
- Multilingual search (Armenian/Russian product names need different ts configs); typo tolerance (pg_trgm) if ever needed.

## 2026-07-31 — Product images: first file upload

**Worked on:** `POST /admin/products/{id}/image` — multipart parsing, content type sniffed from magic bytes (`http.DetectContentType`; filename and client headers ignored as attacker-controlled), 5MB `MaxBytesReader` cap, server-generated filenames, orphan-file cleanup on failed DB update; Go `http.FileServer` at `/uploads/*`; nginx proxy location with cache headers; `uploads_data` volume in both compose stacks; `FormData` path in the frontend client (browser sets multipart boundary itself); ImageSlot thumbnail-as-button UI (hidden file input); images render in catalog/product pages.
**Learned:**
- Never trust uploads: sniff real content type, cap size, generate your own filenames — the three rules of accepting user files.
- The test caught a REAL platform bug: `os.Remove` on a still-open file fails on Windows (fine on Linux) — close before delete; deferred-close was too late. Tests of cleanup paths earn their keep.
- Files don't belong in the DB; the DB stores the URL, the filesystem (a volume, later S3) stores bytes.
- `FormData` uploads must NOT set Content-Type manually — the browser's boundary parameter is required.
- Hidden `<input type="file">` triggered by a styled button is the standard upload UX.
**Incident (same day):** in containers, upload failed with `permission denied` — the api runs as distroless **nonroot** (uid 65532) but Docker created the named volume owned by **root**. Fix: the Dockerfile now ships `/uploads` with `COPY --chown=65532:65532`; Docker copies that ownership into a named volume **on its first initialization** (had to `docker volume rm` the root-owned one). Lesson: non-root containers + named volumes = ownership must come from the image; "works with go run on the host" proves nothing about the container's permission reality.
**Questions / to revisit:**
- Image resizing/thumbnails; S3-compatible storage when hosting matures; nginx serving uploads from a shared volume directly (skip the proxy hop).

## 2026-07-31 — Admin products UI

**Worked on:** AdminProductsPage — create form with **array state** (dynamic variant rows added/removed immutably via map/filter), backend's `variants[i].field` errors mapped onto the exact form row, category `<select>`, major↔minor price conversion isolated at the UI edge (`toMinor`), per-variant inline editors with dirty-tracking save buttons, active/inactive toggle (full-fields PUT), shared `AdminNav` with `NavLink` active styling; product-write hooks invalidate admin + public caches together.
**Learned:**
- Array state in forms: rows live in one array; edits replace the array immutably — `map` for update, `filter` for remove, spread for append.
- Dirty tracking (compare draft vs source, show save only when changed) is derived state — no extra flags needed.
- Money conversion belongs at ONE edge: humans type 1500.00, everything else speaks minor units.
- `NavLink` gives active-tab styling from the router for free.
- Field-error contracts (JSON paths) designed on the backend pay off exactly here.
**Questions / to revisit:**
- Add-variant-to-existing-product; image upload; category management could join AdminNav pattern.

## 2026-07-31 — Admin product management (backend)

**Worked on:** `POST/PUT /admin/products`, `PATCH /admin/variants/{id}`, admin list with `IncludeInactive`; transactional CreateProduct (product+variants all-or-nothing); error mapping by pg **constraint name** (one SQLSTATE 23505 → ErrSlugTaken / ErrSKUTaken / ErrVariantLabelTaken); validation with `variants[i].field` JSON-path keys; slug immutability (public URLs must not break); tests at all three levels incl. rollback-no-orphan integration test; Postman admin requests with chained variables.
**Learned:**
- `pgErr.ConstraintName` distinguishes business meanings behind identical error codes — name constraints deliberately.
- Nested validation errors need addressable keys (`variants[0].sku`) so forms can target inputs.
- Immutable identifiers: anything that is a public URL (slug) or an external reference (SKU on invoices) should not be editable casually.
- Soft delete via `is_active` + a filter flag beats DELETE: orders reference products forever.
- Postman chaining: a test script saves a response id into a variable the next request uses.
**Questions / to revisit:**
- Admin products UI (next session); adding variants to an existing product; image upload.

## 2026-07-31 — Alerting: rules + Alertmanager, fire drill included

**Worked on:** `alerts.yml` with 4 rules (APIDown via the free `up` metric; HighErrorRate; SlowRequests p95; DBPoolSaturated via wait-rate); `evaluation_interval`, `rule_files` and `alerting:` blocks in prometheus.yml; Alertmanager v0.28 service (UI :9093, receiver empty until real hosting — Telegram config documented in place). Fire drill: stopped api → watched pending (45s) → firing (105s) → active in Alertmanager → restarted api → auto-resolved.
**Learned:**
- Alert anatomy: `expr` (a PromQL query) + `for` (flap protection — brief blips never page) + labels/annotations (severity, human-readable context).
- The `up` metric is monitoring-for-free: every scrape target gets liveness alerting without any instrumentation.
- pending → firing → resolved is the full lifecycle; Prometheus evaluates, Alertmanager routes/groups/throttles (group_wait, repeat_interval).
- Alert thresholds encode the SLOs we load-tested: the k6 baseline (p95 ~20ms) justifies alerting at 500ms — alerts and load tests reference the same numbers.
- Test the fire alarm by lighting a real (controlled) fire — an unverified alert rule is a hope, like an unrestored backup.

## 2026-07-31 — k6 load testing: baseline + a real bug found

**Worked on:** `load/catalog-test.js` — two k6 scenarios (ramping browsers 0→20 VUs; 5 constant buyers doing register→cart→checkout with per-VU sessions), SLO thresholds in code (p95<200ms, errors<1%). First run FAILED usefully: k6 v2 resets its cookie jar every iteration → sessions died after iteration 0 (255 × 401s). Fixed by capturing the session cookie into per-VU module state and sending it manually. Final: 3,986 reqs @ 38/s, p95 19ms client / 8.5ms server, 0 errors, ~250 orders; pool wait 0.17s cumulative on 12 conns → no contention.
**Learned:**
- Thresholds = SLOs as code; k6's exit code makes load tests CI-able.
- Client p95 vs server p95 differ by the proxy/network layer — measuring both localizes overhead.
- `mb_db_pool_acquire_wait_seconds_total` is the saturation signal: flat = pool comfortable, climbing = raise pool size or fix slow queries.
- Load tests find *behavioral* bugs too (session handling), not just slowness.
- "No bottleneck at this load" is a legitimate, valuable finding — measured, not assumed; the breaking-point hunt is a separate future experiment.
- Tooling: PowerShell `Select-Object -First` closes the pipe and kills the upstream process mid-run — capture to file instead.

## 2026-07-30 — Incident: web container crash-loop ("host not found in upstream")

**What happened:** nginx crash-looped on `host not found in upstream "api"` while api was healthy. Root cause: the web container was *created* during an earlier failed `up` (port-80 conflict interrupted its network attachment) → it existed with NO networks; restart policies rerun the broken container as-is, never re-create it. Fixed with `up --force-recreate web`.
**Hardening:** nginx.conf now uses `resolver 127.0.0.11` + a variable in `proxy_pass`, deferring DNS to request time — nginx boots even when api is absent (relevant after host restarts, where `depends_on` ordering does not apply). Verified: web restarts cleanly with api stopped; static pages 200, api routes 502, self-heals when api returns.
**Lessons:** `docker inspect <container>` → Networks when behavior "can't happen"; restart ≠ recreate; literal `proxy_pass` binds DNS at boot; graceful degradation beats crash-looping.

## 2026-07-30 — Phase 10 started: Prometheus metrics + Grafana dashboard

**Worked on:** metrics middleware (`mb_http_requests_total`, duration histogram — labeled by chi route PATTERN, never raw path), `/metrics` endpoint (unproxied by nginx → never public), custom `PoolCollector` for pgxpool stats, `mb_orders_created_total` business counter, metrics test; Prometheus v3.5 + Grafana 12 joined the compose stack with provisioned-from-git datasource and 6-panel RED dashboard. Verified: target up, queries answering, traffic visible.
**Learned:**
- Prometheus is PULL-based: services answer /metrics, the server visits. Counters only grow; `rate()` derives per-second speed; histograms bucket latencies so `histogram_quantile()` can compute p95 later.
- Label cardinality is the classic self-inflicted wound: label by route pattern, not URL; every unique label combo is a stored time series.
- The RED method (Rate, Errors, Duration) is the standard first dashboard for a request-driven service.
- Business metrics (orders placed) matter as much as infrastructure metrics — servers can be green while sales are zero.
- Grafana provisioning = dashboards as code in git, surviving container wipes.
**Questions / to revisit:**
- Alerting rules; OpenTelemetry tracing; k6 load test to make these graphs interesting.

## 2026-07-30 — Phase 9 prepared: deploy artifacts + runbook (server pending)

**Worked on:** `deploy/docker-compose.prod.yml` (pulls GHCR images, Caddy TLS edge, MB_ENV=prod); `deploy/Caddyfile` (auto-Let's Encrypt in one line); `deploy/backup.sh` (nightly pg_dump + rotation); CD `deploy` job in CI (SSH pull-and-restart, dormant behind `DEPLOY_ENABLED` variable); `docs/DEPLOYMENT.md` — the full runbook from empty Ubuntu VPS to live HTTPS shop with CD.
**Learned:**
- CI vs CD as separate concerns: certify artifacts vs move them; connected by the registry.
- Caddy's value proposition: TLS issuance/renewal/redirects as defaults, not configuration.
- The server pulls (git + registry) with read-only credentials: deploy key + read:packages PAT — never push credentials on the server.
- Gate not-yet-usable pipeline stages behind repository variables so CI stays green.
- A backup that was never restored is a hope, not a backup.
**Questions / to revisit:**
- Execute the runbook once VPS + domain exist; flip MB_ENV story ends (Secure cookies live).

## 2026-07-29 — Phase 8 complete: the stack containerized

**Worked on:** multi-stage Dockerfiles (Go: deps-layer caching, CGO_ENABLED=0 static build, distroless nonroot final 22.5MB; frontend: npm ci → vite build → nginx 93MB); `api healthcheck` self-probe subcommand (distroless has no curl); nginx.conf (SPA try_files fallback, immutable asset caching, /api proxy via Docker DNS); production compose with health-gated startup chain (postgres healthy → migrate completes → api healthy → web); `.dockerignore` keeping `.env` out of images; GHCR publish job in CI (green master only).
**Learned:**
- Multi-stage builds: the toolchain (~800MB) never ships; only the artifact does. Layer order matters — lockfiles first.
- Distroless: no shell = tiny attack surface; healthchecks must be built into your binary.
- `depends_on` conditions (`service_healthy`, `service_completed_successfully`) encode startup order declaratively; migrations as a one-shot service.
- Not publishing postgres's port = the DB is unreachable from outside the compose network. Security by topology.
- The nginx config is the production twin of Vite's dev proxy — same origin story, same SPA fallback.
- MB_ENV stays dev until HTTPS exists: Secure cookies would break plain-http localhost logins.
**Questions / to revisit:**
- Phase 9: VPS, domain, TLS, CD pulling the GHCR images; MB_ENV=prod then.

## 2026-07-29 — Phase 7: GitHub Actions CI

**Worked on:** `.github/workflows/ci.yml` with three parallel jobs — backend (vet, golangci-lint pinned to local version, build, `go test -race` incl. testcontainers on the runner's Docker), frontend (npm ci, lint, vitest, tsc+build), e2e (Postgres service container with healthcheck, migrations via `go run migrate@version`, seed via psql, Playwright with trace upload on failure). README badge. `reuseExistingServer: !process.env.CI` for Playwright.
**Learned:**
- CI = the local quality gate, executed by a robot on every push; jobs run in parallel on clean machines, so "works on my machine" can't hide.
- `npm ci` vs `npm install`: ci installs exactly the lockfile and never mutates it — the only correct choice for CI.
- Service containers are CI's docker-compose: Postgres per job, health-gated.
- Pin tool versions in CI to match local (golangci-lint) or chase phantom differences.
- `-race` runs on Linux runners for free (cgo present) — the reason it's delegated to CI from Windows.
- Branch protection is plan-gated for private repos: decided CI-status-without-enforcement (decision #11).
**Questions / to revisit:**
- Start the PR habit with the next feature; CI badge stays red/green truth.

## 2026-07-29 — Phase 6 complete: frontend tests (Vitest + Playwright)

**Worked on:** Vitest + Testing Library setup (jsdom, setup file with jest-dom matchers + cleanup); formatPrice unit tests (locale pinned to en-US for determinism); ProductCard component tests (render → assert via accessible queries, MemoryRouter for Link context); Playwright e2e purchase flow with dual webServer config (auto-starts Go + Vite, reuses running ones); trace-on-failure debugging.
**Learned:**
- Component tests query the DOM like a user would (`getByRole`, `getByText`) — testing behavior, not implementation details.
- The e2e failure snapshot exposed a REAL accessibility bug: a Link wrapping a card computed no accessible name; `aria-label` fixed both the screen-reader experience and the test.
- Vitest and Playwright must not see each other's test files (`test.exclude`).
- Locale-dependent formatting is a test flakiness source — pin it.
- The pyramid's economics end-to-end: 7 component tests in ~150ms; 1 browser e2e in ~1.3s covering the whole stack.
**Questions / to revisit:**
- More e2e scenarios later (admin flow, insufficient stock); coverage reporting in CI.

## 2026-07-29 — Phase 6 (backend): the test pyramid

**Worked on:** table-driven domain tests (state machine, cart math, validation); api handler tests with an in-memory `fakeStore` satisfying `api.Store` + `httptest` through the real router/middleware (auth matrix 401/403/201); testcontainers integration tests — one throwaway Postgres per package run (`TestMain`), real migrations via migrate-as-library (iofs source), `resetDB` truncation between tests; checkout tests incl. rollback-on-insufficient-stock and the formalized concurrency race (10 goroutines, stock 3).
**Learned:**
- The pyramid in practice: domain tests run in μs, fake-store handler tests in ms, container tests in seconds — write many of the cheap ones, few of the expensive ones.
- Consumer-side interfaces made the fake store trivial — the design decision from Phase 2 paid off exactly as promised.
- `TestMain` = per-package setup/teardown; `flag.Parse()` needed before `testing.Short()` there.
- Test against the real migrations — the test schema can't drift from prod.
- Verify effects in the DB, not just return values (stock decremented, cart cleared, rollback left everything untouched).
- `go test -short` as the no-Docker fast path; `-race` needs cgo (absent on Windows) → run it in Linux CI.
- errcheck caught an unchecked `Close()` in my own test code — linters lint tests too.
**Questions / to revisit:**
- Vitest component tests + Playwright e2e (rest of Phase 6).
- Auth handler tests (register/login) against the fake; coverage reporting.

## 2026-07-29 — Phase 5 complete: shopping UI

**Worked on:** cart/orders/admin-orders API client + hooks; CartPage (qty +/−, remove, checkout with error surface); OrdersPage; AdminOrdersPage (status transition buttons from a client-side mirror of the state machine); real AddToCartButton on ProductPage (out-of-stock / sign-in-to-buy / in-cart states); header cart badge with live count.
**Learned:**
- `enabled:` option gates queries on preconditions (no cart fetch while anonymous).
- Derived UI state: the add-to-cart button's four states all derive from existing queries — no new state needed.
- Mutation → invalidation fan-out: checkout touches cart+orders+products (stock!), and the UI updates everywhere without a reload.
- Client-side mirror of a server state machine is fine for UX as long as the server enforces (409 on race).
**Questions / to revisit:**
- Product/variant management UI for admin; anonymous carts; payments (Phase 10).

## 2026-07-29 — Phase 5 (backend): cart, transactional checkout, order state machine

**Worked on:** migration 000004 (cart_items with composite PK, orders, order_items with snapshots); cart store (upsert via `ON CONFLICT DO UPDATE`, FK violation → 404); `CreateOrder` transaction (`FOR UPDATE OF v` row locks, deterministic lock order, stock check → decrement → snapshot → clear cart); order state machine with cancel-restores-stock; `requireUser` middleware; endpoints `/cart`, `/cart/items`, `/orders`, admin `/admin/orders(+/{id}/status)`; Postman folders. Live concurrency test: stock=1, two parallel checkouts → exactly one 201.
**Learned:**
- A transaction = all-or-nothing; `defer tx.Rollback()` after `Begin` guarantees cleanup on every path (RAII feeling); rollback after commit is a no-op.
- `SELECT ... FOR UPDATE` locks rows so concurrent transactions queue; `ORDER BY` in the locking query = consistent lock order = no deadlocks.
- Snapshots (`price_minor_snapshot`, `name_snapshot`) make orders immune to later catalog edits.
- Composite primary keys model "one row per (user, variant)" naturally; upsert = `INSERT ... ON CONFLICT ... DO UPDATE`.
- State machines as data (`map[from][]to`) keep transition rules in one testable place.
- PUT with set-semantics is idempotent — retries are safe (matters on flaky networks).
**Questions / to revisit:**
- Frontend cart/checkout/orders UI — next session.
- Payments stub; expired pending-order cleanup; cart price-change warnings.

## 2026-07-28 — Phase 4 complete: frontend auth UI

**Worked on:** `useMe` (401→null mapping), login/register/logout/createCategory mutations; LoginPage (controlled inputs, mode toggle, per-field API errors); AuthStatus header widget (Sign in ↔ email + Sign out + Admin link); AdminPage with category form + list; routes /login and /admin; generic `request<T>` extended for POST/204.
**Learned:**
- `useMutation` for writes vs `useQuery` for reads; after a write either `setQueryData` (we hold the fresh value) or `invalidateQueries` (server knows best).
- Controlled inputs: React state owns the field value; `e.preventDefault()` stops the browser's own form submission.
- Anonymous is a state, not an error — mapping 401 to `null` keeps `useMe` clean.
- Client-side route guards are UX only; the backend middleware is the actual security boundary.
- The browser attaches HttpOnly cookies automatically — frontend code never sees or touches the session token.
**Questions / to revisit:**
- Product management UI for admin (with Phase 5+); logout everywhere; email verification (Phase 10 maybe).

## 2026-07-28 — Phase 4 (backend): sessions, bcrypt, admin gate

**Worked on:** migration 000003 (users, sessions with hashed tokens); bcrypt registration/login; session cookie (HttpOnly, SameSite=Lax, Secure=!dev, 7d TTL); `withUser` context middleware + `requireAdmin`; `/api/v1/auth/*` endpoints; category POST moved to `/api/v1/admin/categories`; Postman restructured (Auth + Admin folders, cookie-jar flows). Full lifecycle verified with curl cookie jar, including SQL role promotion taking effect on the live session.
**Learned:**
- bcrypt: deliberately slow + salted → rainbow tables and brute force become impractical; `CompareHashAndPassword` never exposes the hash comparison.
- Session tokens: crypto/rand (never math/rand); DB stores SHA-256 of the token so a DB leak can't be replayed; raw token exists only in the cookie.
- Cookie flags: HttpOnly (XSS can't read), Secure (HTTPS only), SameSite=Lax (CSRF baseline).
- Same 401 for wrong email and wrong password — user enumeration defense.
- 401 vs 403: unauthenticated vs authenticated-but-not-allowed.
- `context.WithValue` with an unexported key type: per-request data flows through the call chain without globals.
- Server-side sessions mean role changes apply instantly (the JOIN reads current role per request) — a real trade-off vs JWT, where stale claims live until expiry.
**Questions / to revisit:**
- Frontend auth UI (forms, auth context, admin area) — next session.
- Later hardening: login rate limiting, session renewal, expired-session cleanup job.

## 2026-07-28 — Phase 3 complete: react-router + product detail page

**Worked on:** react-router v7 (`BrowserRouter`, `Routes`, `Link`, `useParams`); `/products/:slug` detail page with variant picker (selected-variant state, out-of-stock disabling, 404 handling via `ApiError.status`); ProductCard wrapped in `Link`; `formatPrice` moved to `src/lib/format.ts`; disabled "Add to cart" placeholder for Phase 5.
**Learned:**
- Client-side routing: the URL changes but no server request happens — the router renders a different component; deep links work because the dev server (later Nginx) serves index.html for any non-file path (history fallback).
- `useParams` reads URL segments; the URL is state too — shareable/bookmarkable, unlike `useState`.
- Distinguishing 404 from other errors on the frontend via the typed `ApiError`.
- Vite HMR picked up new files into the running dev server without restart.
**Questions / to revisit:**
- (none)

## 2026-07-26 — Phase 3 started: React + TypeScript catalog page

**Worked on:** Vite react-ts scaffold; Tailwind v4 (`@tailwindcss/vite` plugin); typed API layer (`src/api/types.ts` mirrors Go DTOs, `client.ts` with `ApiError` + generic `request<T>`, `hooks.ts` with TanStack Query); CatalogPage with category filter chips, loading/error states, ProductCard with variant prices; Vite dev proxy `/api → :8080` (no CORS needed). Verified end-to-end: browser → proxy → Go → Postgres.
**Learned:**
- Frontend types don't travel over the wire — `types.ts` is a *promise* about JSON shape; the compiler enforces our own consistency, not the backend's (OpenAPI codegen later closes that gap).
- TanStack Query: `queryKey` identifies the cache entry; params in the key = per-filter caching; `isPending/isError/data` replaces hand-rolled fetch state.
- React mental model: UI = f(state); `useState` + re-render instead of imperative DOM updates.
- `erasableSyntaxOnly`: constructor parameter properties are TS syntax that *generates* JS — modern configs forbid non-erasable TS.
- Vite dev proxy = same-origin in dev, mirroring Nginx in prod — CORS becomes unnecessary in both.
**Questions / to revisit:**
- TypeScript handbook + React docs reading still pending (checkbox open).
- Product detail page + react-router next.

## 2026-07-26 — Phase 2: products + variants, pagination, seed data

**Worked on:** migration 000002 (products, product_variants: FKs with RESTRICT/CASCADE, CHECK constraints, composite UNIQUE, explicit FK indexes); idempotent seed script (VALUES-join inserts, ON CONFLICT DO NOTHING); `ListProducts` (filter + pagination + total) and `GetProductBySlug`; N+1 avoided via `WHERE product_id = ANY($1)`; generic `paginated[T]` envelope; chi URL params; interface embedding (`Store` = `CategoryStore` + `ProductStore`). All 6 endpoint paths verified.
**Learned:**
- FK delete policies say what deletion *means*: RESTRICT (category with products = error) vs CASCADE (variants die with product).
- Postgres does not auto-index FK columns — create those indexes yourself.
- The N+1 problem and the batch fix: load children for a whole page in one `= ANY(ids)` query.
- `($1 = '' OR col = $1)` — optional filters without string-building SQL.
- Go generics (`paginated[T any]`) — like C++ templates but constraint-based, no header bloat.
- Query params are untrusted input: parse with defaults, clamp ranges.
- Smart App Control blocks fresh unsigned `go build` output; `go run` (build cache) passes — needs a permanent decision (see below).
**Questions / to revisit:**
- Smart App Control vs local dev: decide whether to turn it off (Windows Security → App & browser control) — it will keep blocking `bin\api.exe` and possibly air's `tmp\api.exe`.

## 2026-07-26 — Phase 2: pgx store layer + first real endpoints

**Worked on:** `internal/domain` (Category + validation + `ErrSlugTaken` sentinel), `internal/store` (pgxpool, ListCategories, CreateCategory), consumer-side `CategoryStore` interface in `api`, DTOs, `GET/POST /api/v1/categories` with 201/400/409 handling, `main` refactored to `run() error` pattern, godotenv for dev, Postman Catalog folder with pre-request scripts and tests. All 6 request paths verified with curl.
**Learned:**
- Connection pool: handlers borrow/return connections concurrently; `pgxpool.New` + startup `Ping` = fail fast.
- Parameterized queries (`$1, $2`) — the only defense against SQL injection; never string-concatenate SQL.
- Sentinel error flow across layers: pg error 23505 → `errors.As` → `domain.ErrSlugTaken` → `errors.Is` in handler → HTTP 409. Layers stay decoupled.
- Interfaces belong at the consumer (`api.CategoryStore`), satisfied implicitly — enables fake stores in tests.
- `INSERT ... RETURNING` fetches DB-generated values in the same round-trip.
- nil slice marshals to JSON `null`, empty slice to `[]` — APIs must return `[]`.
- Request hygiene: `http.MaxBytesReader` (body cap) + `DisallowUnknownFields` (typo'd JSON keys fail loudly).
- `run() error` pattern: `os.Exit` skips `defer`s, so main delegates to a function that returns errors.
- PowerShell 5.1 mangles embedded quotes for native exes — pass JSON to curl via `-d "@file"`.
**Questions / to revisit:**
- Products + variants schema and endpoints; pagination; seed script.

## 2026-07-24 — Phase 2 started: Postgres in Docker, first migration

**Worked on:** `deploy/docker-compose.dev.yml` (postgres:17-alpine, named volume, healthcheck, env-based secrets with git-ignored `.env` + committed `.env.example`); installed `migrate` CLI; migration 000001 (categories table); tested up → down → up; fixed broken `.gitignore` inline comments and untracked air build logs.
**Learned:**
- `.gitignore` does not support inline `#` comments — the comment becomes part of the pattern.
- Compose: `${VAR:-default}` vs `${VAR:?error}`; named volumes survive `docker compose down`; healthcheck gates dependent services.
- Migrations are versioned, append-only schema changes; `schema_migrations` table tracks the current version + a dirty flag; every up needs a working down.
- Postgres: `GENERATED ALWAYS AS IDENTITY` (modern SERIAL), `TEXT` is idiomatic (no VARCHAR(n) needed), `TIMESTAMPTZ` for timestamps, UNIQUE constraint creates an index automatically.
- Windows: `migrate -path` needs forward-slash/relative paths (it builds a `file://` URL).
**Questions / to revisit:**
- (none yet)

## 2026-07-24 — Phase 1 complete: structured API, middleware, graceful shutdown

**Worked on:** split `main.go` into `internal/api` + `internal/config`; chi router; request-logging and panic-recovery middleware; JSON respond helpers with the standard error envelope; env-based config; `http.Server` timeouts; graceful shutdown with `signal.NotifyContext` + `srv.Shutdown`; dev-only `/debug/slow` endpoint; Delve + VS Code F5 debugging; `.air.toml` and `.golangci.yml`.
**Learned:**
- Middleware = decorator pattern over `http.Handler`; chain order matters; closures capture dependencies.
- `defer` + `recover` only work together during panic unwinding — same mechanism as destructors during C++ exception unwinding.
- Every request runs in its own goroutine → handlers must be concurrency-safe.
- `select` waits on multiple channels at once (like `WaitForMultipleObjects`); `r.Context()` is cancelled when the client disconnects.
- Graceful shutdown: `signal.NotifyContext` → `<-ctx.Done()` → `srv.Shutdown(ctxWithTimeout)`; `ListenAndServe` returns `http.ErrServerClosed` on purpose then.
- `errcheck` forces every error to be handled or explicitly discarded (`_ =`) — `[[nodiscard]]` everywhere.
**Questions / to revisit:**
- Test graceful shutdown manually (Ctrl+C during `/debug/slow`).

## 2026-07-02 — Phase 0: Environment Setup ✅

**Worked on:** full dev environment on Windows — installed Go 1.26.4, Node.js 24.18 LTS, golangci-lint, air, VS Code extensions (Go, ESLint, Prettier, Tailwind); verified Docker; created private GitHub repo and pushed (`gh repo create ... --push`).
**Learned:**
- `go install <module>@latest` compiles and installs Go CLI tools into `%USERPROFILE%\go\bin` — that dir must be on PATH.
- Git identity resolution: repo-local config overrides global (`git config user.email` vs `--global`).
- `gh` (GitHub CLI) can create a repo from an existing local one and set up the `origin` remote + tracking branch in one command.
**Questions / to revisit:**
- Is the commit e-mail added to the GitHub account (Nerses01)? If not, commits won't link to the profile — check GitHub → Settings → Emails.

## 2026-07-02 — Project kickoff

**Worked on:** project planning — goals, tech stack, architecture, phased roadmap; repository initialized.
**Learned:**
- How a full-stack project is structured: monorepo with backend / frontend / deploy / CI separation.
- Why Go fits a C++ developer (compiled, typed) and why sessions-before-JWT, money-as-integers, REST-before-GraphQL.
**Questions / to revisit:**
- (none yet)
