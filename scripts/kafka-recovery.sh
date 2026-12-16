#!/usr/bin/env bash
# Only for a disposable stack after delivery-verify. Never run against shared data.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ ${COMPOSE_PROJECT_NAME:-} =~ ^hos001-[a-z0-9]+$ && ${HEALTHOS_DISPOSABLE:-} == 1 ]] || {
  echo "Requires an isolated hos001-<suffix> project and HEALTHOS_DISPOSABLE=1" >&2
  exit 1
}
export HEALTHOS_UID="$(id -u)" HEALTHOS_GID="$(id -g)"
compose=(docker compose --profile events)
[[ $("${compose[@]}" ps -q worker | wc -l) == 1 ]]
# Only the test controller can inspect blocking locks. Workers stay on control_app.
query() {
  "${compose[@]}" exec -T postgres bash -ec 'PGPASSWORD=$(cat /run/secrets/db_admin) psql -X -U postgres -d healthos_control -v ON_ERROR_STOP=1 -qAt -c "$1"' _ "$1"
}
seed() {
  id=$("${compose[@]}" exec -T worker /healthos-worker seed)
  [[ "$id" =~ ^[0-9a-f-]{36}$ ]]
}
wait_sql() {
  local deadline=$((SECONDS+${2:-90}))
  until [[ $(query "$1") == t ]]; do
    if (( SECONDS >= deadline )); then echo "Database condition timed out" >&2; return 1; fi
    sleep 0.3
  done
}
delivered() {
  wait_sql "SELECT published_at IS NOT NULL AND (SELECT count(*) FROM healthos.dev_effect WHERE event_id='$id')=1 AND (SELECT count(*) FROM healthos.dev_delivery_observation WHERE event_id='$id')=1 FROM healthos.dev_outbox WHERE event_id='$id'"
}
group() {
  "${compose[@]}" exec -T -e KAFKA_HEAP_OPTS="-Xms64m -Xmx256m" kafka /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server kafka:9092 --describe --group healthos-dev-delivery-v1 "$@"
}
stable() {
  local deadline=$((SECONDS+100))
  until group --state | awk -v n="$1" '$1=="healthos-dev-delivery-v1" && $(NF-1)=="Stable" && $NF==n {ok=1} END {exit !ok}'; do
    (( SECONDS < deadline )) || { echo "Group did not stabilize" >&2; return 1; }
    sleep 2
  done
  echo "Stable group with $1 consumer(s)"
}
offset() {
  group | awk '$2=="healthos.dev.delivery.v1" && $3==0 && $4~/^[0-9]+$/ {print $4}'
}
release() {
  query "SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE application_name='hos001-lock' AND wait_event='PgSleep' AND datname=current_database()" >/dev/null
  wait "$locker" || true
  unset locker
}
recover() {
  if [[ -n ${locker:-} ]]; then release; fi
  "${compose[@]}" up -d --wait --wait-timeout 240 kafka
  "${compose[@]}" up -d --no-deps --scale worker=1 worker
}
trap recover EXIT
stable 1
"${compose[@]}" up -d --no-deps --scale worker=2 worker
stable 2
seed
delivered
"${compose[@]}" up -d --no-deps --scale worker=1 worker
stable 1
"${compose[@]}" stop kafka
seed
wait_sql "SELECT attempts>0 AND published_at IS NULL AND quarantined_at IS NULL FROM healthos.dev_outbox WHERE event_id='$id'"
echo "Broker offline, publication failed and remained pending"
"${compose[@]}" up -d --wait --wait-timeout 240 kafka
delivered
stable 1
before=$(offset)
[[ "$before" =~ ^[0-9]+$ ]]
# Block the last write of Apply, before its transaction and Kafka offset commit.
query "BEGIN; SET LOCAL application_name='hos001-lock'; LOCK healthos.dev_delivery_observation IN ACCESS EXCLUSIVE MODE; SELECT pg_sleep(60); ROLLBACK" >/dev/null 2>&1 &
locker=$!
wait_sql "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE application_name='hos001-lock' AND wait_event='PgSleep')" 10
seed
wait_sql "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE usename='control_app' AND wait_event_type='Lock' AND query LIKE 'INSERT INTO healthos.dev_delivery_observation%')" 30
"${compose[@]}" kill -s SIGKILL worker
release
[[ $(offset) == "$before" ]]
[[ $(query "SELECT count(*) FROM healthos.dev_effect WHERE event_id='$id'") == 0 ]]
echo "Consumer killed during Apply, no committed effect or offset advancement"
"${compose[@]}" up -d --no-deps worker
delivered
stable 1
[[ $(offset) == "$((before+1))" ]]
echo "Redelivery committed exactly one effect and advanced one offset"
trap - EXIT
