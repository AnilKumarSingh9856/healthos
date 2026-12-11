#!/usr/bin/env bash
# Synthetic local broker checks; no product data and no topic deletion.
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:-}
case "$mode" in init|verify|verify-restart) ;; *) echo "Usage: $0 init|verify|verify-restart" >&2; exit 2;; esac
[[ $# == 1 ]] || exit 2
topic=healthos.dev.foundation.smoke.v1
bootstrap=kafka:9092
compose=(docker compose --profile events)
fail() { echo "$*" >&2; exit 1; }
cli() {
  local executable=$1
  shift
  timeout 90 "${compose[@]}" exec -T -e KAFKA_HEAP_OPTS="-Xms64m -Xmx256m" kafka "/opt/kafka/bin/$executable" --bootstrap-server "$bootstrap" "$@"
}
# Serialize this test on the local host; external producers must not use this topic.
command -v flock >/dev/null || fail "flock required"
command -v timeout >/dev/null || fail "timeout required"
[[ ! -L .secrets && ! -L .secrets/kafka-smoke.lock ]] || fail "Refusing symlinked local lock path"
mkdir -p .secrets
chmod 700 .secrets
exec 9>.secrets/kafka-smoke.lock
flock -n 9 || fail "Another Kafka smoke check is running"
cli kafka-topics.sh --create --if-not-exists --topic "$topic" --partitions 1 --replication-factor 1 \
  --config cleanup.policy=delete --config retention.ms=86400000 --config retention.bytes=67108864 --config segment.bytes=16777216 --config min.insync.replicas=1
description=$(cli kafka-topics.sh --describe --topic "$topic")
[[ "$description" =~ PartitionCount:[[:space:]]*1[[:space:]] ]] || fail "Unexpected partition count"
[[ "$description" =~ ReplicationFactor:[[:space:]]*1[[:space:]] ]] || fail "Unexpected replication factor"
for config in cleanup.policy=delete retention.ms=86400000 retention.bytes=67108864 segment.bytes=16777216 min.insync.replicas=1; do
  [[ "$description" == *"$config"* ]] || fail "Unexpected topic configuration: $config"
done
echo "Synthetic topic configuration verified."
[[ "$mode" != init ]] || exit 0
latest_offset() {
  local output
  output=$(cli kafka-get-offsets.sh --topic "$topic" --time -1) || return 1
  [[ "$output" =~ ^healthos\.dev\.foundation\.smoke\.v1:0:([0-9]+)$ ]] || { echo "Unexpected offset output" >&2; return 1; }
  printf '%s' "${BASH_REMATCH[1]}"
}
start=$(latest_offset)
aggregate_id=$(cat /proc/sys/kernel/random/uuid)
correlation_id=$(cat /proc/sys/kernel/random/uuid)
event_one=$(cat /proc/sys/kernel/random/uuid)
event_two=$(cat /proc/sys/kernel/random/uuid)
timestamp=$(date -u +%Y-%m-%dT%H:%M:%SZ)
make_event() {
  printf '{"event_id":"%s","type":"foundation.smoke.v1","schema_version":1,"tenant_id":null,"aggregate_id":"%s","aggregate_version":%s,"occurred_at":"%s","correlation_id":"%s","payload":{"sequence":%s}}' "$1" "$aggregate_id" "$2" "$timestamp" "$correlation_id" "$2"
}
first=$(make_event "$event_one" 1)
second=$(make_event "$event_two" 2)
expected=$(printf '%s\n%s' "$first" "$second")
printf '%s\n' "$expected" | cli kafka-console-producer.sh --topic "$topic" \
  --producer-property acks=all --producer-property enable.idempotence=true \
  --producer-property delivery.timeout.ms=30000 --producer-property request.timeout.ms=10000
assert_records() {
  local end actual
  end=$(latest_offset)
  [[ "$end" == "$((start+2))" ]] || fail "Expected exactly two new records; check for concurrent writers or failed production"
  actual=$(cli kafka-console-consumer.sh --topic "$topic" --partition 0 --offset "$start" --max-messages 2 --timeout-ms 20000 --consumer-property isolation.level=read_committed)
  [[ "$actual" == "$expected" ]] || fail "Payload or partition order mismatch"
}
assert_records
echo "Acknowledged publish and exact partition-order replay passed."
if [[ "$mode" == verify-restart ]]; then
  # Explicitly requested developer-only recreation; named volume is retained.
  timeout 300 "${compose[@]}" up -d --no-deps --force-recreate --wait --wait-timeout 240 kafka
  assert_records
  echo "Exact records survived broker container recreation."
fi
