#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
compose=(docker compose --profile events)
topic=healthos.dev.delivery.v1
"${compose[@]}" exec -T -e KAFKA_HEAP_OPTS="-Xms64m -Xmx256m" kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:9092 --create --if-not-exists --topic "$topic" --partitions 1 --replication-factor 1 --config retention.ms=86400000 --config retention.bytes=67108864 --config segment.bytes=16777216
"${compose[@]}" up -d --build worker
id=$("${compose[@]}" exec -T worker /healthos-worker seed)
[[ "$id" =~ ^[0-9a-f-]{36}$ ]] || { echo "Invalid seed ID" >&2; exit 1; }
# Controlled local verification uses the database admin; never display its credential.
query() {
  "${compose[@]}" exec -T postgres bash -c 'PGPASSWORD=$(cat /run/secrets/db_admin) psql -X -U postgres -d healthos_control -v ON_ERROR_STOP=1 -qAt -c "$1"' _ "$1"
}
wait_effect() {
  local expected=$1 result
  for ((i=0;i<60;i++)); do
    result=$(query "SELECT (SELECT count(*) FROM healthos.dev_effect WHERE event_id='$id') || ':' || (SELECT count(*) FROM healthos.dev_outbox WHERE event_id='$id' AND published_at IS NOT NULL) || ':' || (SELECT count(*) FROM healthos.dev_delivery_observation WHERE event_id='$id')")
    [[ "$result" == "1:1:$expected" ]] && return 0
    sleep 2
  done
  echo "Delivery did not complete" >&2
  return 1
}
wait_effect 1
# Force a redelivery after durable publication to exercise the duplicate-safe effect.
query "UPDATE healthos.dev_outbox SET published_at=NULL,next_attempt_at=now() WHERE event_id='$id' AND published_at IS NOT NULL" >/dev/null
wait_effect 2
echo "Synthetic delivery and republish check completed (one durable effect)."
