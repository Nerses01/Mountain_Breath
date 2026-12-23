#!/bin/sh
# The cluster's nightly backup, step 2 of 2 (PLAN_KUBERNETES K6): restore
# the dump backup.sh just wrote into a scratch database, and compare it with
# the live one. A backup nobody has restored is a hope, so here every one
# is restored the night it is made. On the laptop this is done by hand:
# deploy/restore.sh --drill, whose ideas these are.
set -euo pipefail

log() { printf '%s drill: %s\n' "$(date -u '+%F %TZ')" "$*"; }
fail() { log "FAILED: $*"; exit 1; }
drill_db=mb_restore_drill

cd /backups
dump=$(ls -1t mb_*.dump 2>/dev/null | head -n 1 || true)
[ -n "$dump" ] || fail "no dump on the backups disk"

# Does the archive parse? Its table of contents, without any database.
entries=$(pg_restore --list "$dump" | grep -c '^[0-9]' || true)
[ "$entries" -gt 0 ] || fail "$dump has an empty table of contents"
log "$dump parses: $entries archive entries"

# The scratch database goes on the way out, whatever happens below. The
# `|| true` matters: set -e still holds inside the trap, and a failed drop
# must not turn a passed drill into a failed one (decision #121's lesson).
trap 'dropdb --if-exists "$drill_db" || true' EXIT
dropdb --if-exists "$drill_db" # what a drill that died left behind
createdb "$drill_db"

# --exit-on-error: the first failed statement fails the drill, instead of
# "N errors ignored" at the end. --no-owner: whoever restores owns it all.
pg_restore --dbname="$drill_db" --no-owner --exit-on-error "$dump"

# The questions the shop asks of its data, of a database by name.
counts() {
    psql -Atq -v ON_ERROR_STOP=1 -d "$1" -c \
        "select (select count(*) from products) || ' products, ' ||
                (select count(*) from orders)   || ' orders, '   ||
                (select count(*) from users)    || ' users, schema version ' ||
                (select version from schema_migrations)"
}
restored=$(counts "$drill_db")
live=$(counts "$PGDATABASE")
log "restored: $restored"
log "live:     $live"
if [ "$restored" = "$live" ]; then
    log "row counts match"
else
    # Not a failure: the shop may have taken an order since the dump.
    log "row counts differ: the live database changed after $dump was made"
fi

# The uploads archive the backup recorded: does every byte of it read back?
archive=""
if [ -f uploads.fingerprint ]; then
    read -r _ archive < uploads.fingerprint || true
fi
if [ -n "$archive" ] && [ -f "$archive" ]; then
    files=$(tar -tzf "$archive" | grep -c -v '/$' || true)
    log "$archive reads back: $files files (live: $(find /uploads -type f | wc -l))"
else
    fail "no uploads archive: photos and videos could not be restored"
fi

log "DRILL PASSED: $dump restores"
