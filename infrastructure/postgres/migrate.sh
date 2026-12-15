#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
mode=${1:-apply}
through_control=0
if [[ "$mode" == --ci-through-control-0004 && "${HEALTHOS_CI_MIGRATION_FIXTURE:-}" == 1 ]]; then
  through_control=4
  mode=apply
fi
[[ $# -le 1 && ( "$mode" == apply || "$mode" == --verify ) ]] || exit 2
for plane in control tenant; do
  role="${plane}_migrator"
  db="healthos_$plane"
  # Bootstrap v1 is deliberately idempotent. A previous untracked v1 is adopted
  # only by replaying the existing bootstrap; later migrations are immutable.
  if [[ "$mode" == apply ]]; then
    db_psql "$role" "$db" "$role" --single-transaction --file="/migrations/$plane/0001_foundation.up.sql"
    db_psql "$role" "$db" "$role" --single-transaction -c "SELECT pg_advisory_xact_lock(728002); ALTER TABLE healthos.schema_migrations ADD COLUMN IF NOT EXISTS checksum text;"
  fi
  for file in /migrations/"$plane"/*.up.sql; do
    name=$(basename "$file")
    [[ "$name" =~ ^([0-9]{4})_[a-z0-9_]+\.up\.sql$ ]] || exit 1
    version=$((10#${BASH_REMATCH[1]}))
    if [[ "$plane" == control ]] && (( through_control > 0 && version > through_control )); then
      continue
    fi
    hash=$(sha256sum "$file" | cut -d ' ' -f 1)
    legacy_hash="$hash"
    # Only this reviewed version has a forward-compatible corrected variant.
    # Preserve original applied checksums and apply corrected bytes to new upgrades.
    if [[ "$plane" == control && "$version" == 5 ]]; then
      file="/migrations/control/revisions/0005_identity_identifiers.up.sql"
      hash=$(sha256sum "$file" | cut -d ' ' -f 1)
    fi
    if [[ "$mode" == --verify ]]; then
      actual=$(db_psql "$role" "$db" "$role" -qAt -c "SELECT checksum FROM healthos.schema_migrations WHERE version=$version")
      [[ "$actual" == "$hash" || "$actual" == "$legacy_hash" ]] || { echo "Missing or changed migration: $plane/$name" >&2; exit 1; }
      continue
    fi
    # One psql session + transaction per migration, with advisory lock.
    {
      printf '%s\n' 'SELECT pg_advisory_xact_lock(728002);'
      printf "SELECT EXISTS (SELECT 1 FROM healthos.schema_migrations WHERE version=%s AND checksum IS NOT NULL AND checksum NOT IN ('%s','%s')) AS mismatch \\gset\n" "$version" "$hash" "$legacy_hash"
      printf '%s\n' '\if :mismatch' 'DO $$ BEGIN RAISE EXCEPTION '\''migration checksum mismatch'\''; END $$;' '\endif'
      printf "SELECT EXISTS (SELECT 1 FROM healthos.schema_migrations WHERE version=%s) AS applied \\gset\n" "$version"
      printf '%s\n' '\if :applied'
      if [[ "$version" == 1 ]]; then
        printf "UPDATE healthos.schema_migrations SET checksum='%s' WHERE version=1 AND checksum IS NULL;\n" "$hash"
      else
        printf "DO \$\$ BEGIN IF EXISTS (SELECT 1 FROM healthos.schema_migrations WHERE version=%s AND checksum IS NULL) THEN RAISE EXCEPTION 'untracked migration'; END IF; END \$\$;\n" "$version"
      fi
      printf '%s\n' '\else'
      printf '\\i %s\n' "$file"
      printf "INSERT INTO healthos.schema_migrations(version,name,checksum) VALUES (%s,'%s','%s');\n" "$version" "$name" "$hash"
      printf '%s\n' '\endif'
    } | db_psql "$role" "$db" "$role" --single-transaction --file=-
  done
done
echo "Migration verification/application completed."
