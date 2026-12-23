#!/bin/sh
# The cluster's nightly backup, step 1 of 2 (PLAN_KUBERNETES K6): the
# database and the uploads, onto the backups disk. Step 2, drill.sh, then
# restores what this wrote. Run by the backup CronJob (../backup.yaml) in
# the postgres image, whose /bin/sh is BusyBox.
#
# The ideas are deploy/backup.sh's, which explains each at length: a .part
# file renamed only when complete, the archive's table of contents read
# back at once, uploads archived only when they changed, retention by count.
# The script is not: that one reaches Postgres through `docker compose
# exec`. Here the database is a network address (PGHOST and friends, set by
# the CronJob), and the uploads are a disk mounted at /uploads.
set -euo pipefail

log() { printf '%s backup: %s\n' "$(date -u '+%F %TZ')" "$*"; }
keep="${MB_BACKUP_KEEP:-14}"

cd /backups
rm -f ./*.part # what a run that died halfway left behind
# UTC, and the Z says so: the node's clock knows no time zone.
stamp=$(date -u +%F_%H%M%SZ)

# 0. Wait until Postgres answers, 15 tries at most. This Pod may start before
# the network policy that lets it in reaches its node: on k3s, under a
# second (PLAN_KUBERNETES K8). Failing at once does not help: the Job's retry
# is a new Pod, with a new address, which meets the same second.
tries=0
until pg_isready --quiet --timeout=2; do
    tries=$((tries + 1))
    [ "$tries" -lt 15 ] || { log "no answer from $PGHOST"; exit 1; }
    sleep 1
done
[ "$tries" -eq 0 ] || log "postgres answered after $tries refused tries"

# 1. The database. pg_dump comes from the same image as the server, so it is
# never older than the server it reads, which pg_dump refuses.
log "dumping $PGDATABASE from $PGHOST"
pg_dump --format=custom --file="mb_$stamp.dump.part"
pg_restore --list "mb_$stamp.dump.part" > /dev/null
mv "mb_$stamp.dump.part" "mb_$stamp.dump"
log "database archive ok: mb_$stamp.dump ($(du -h "mb_$stamp.dump" | cut -f1))"

# 2. The uploads, archived only when their list of files changed.
fingerprint=$(cd /uploads && find . -type f -exec stat -c '%n %s %Y' {} + | sort | sha256sum | cut -d' ' -f1)
last="" last_archive=""
if [ -f uploads.fingerprint ]; then
    read -r last last_archive < uploads.fingerprint || true
fi
if [ "$fingerprint" = "$last" ] && [ -f "$last_archive" ]; then
    log "uploads unchanged since $last_archive"
else
    tar -czf "uploads_$stamp.tar.gz.part" -C /uploads .
    mv "uploads_$stamp.tar.gz.part" "uploads_$stamp.tar.gz"
    printf '%s %s\n' "$fingerprint" "uploads_$stamp.tar.gz" > uploads.fingerprint
    log "uploads archive ok: uploads_$stamp.tar.gz ($(du -h "uploads_$stamp.tar.gz" | cut -f1))"
fi

# 3. Keep the newest $keep of each, by count: an age rule keeps deleting
# after backups stop, until nothing is left (deploy/backup.sh says more).
prune() { ls -1t $1 2>/dev/null | tail -n +"$((keep + 1))" | xargs -r rm -- ; }
prune 'mb_*.dump'
prune 'uploads_*.tar.gz'
log "done: $(ls -1 mb_*.dump | wc -l) dumps on the disk, the newest $keep kept"
