#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
mode=${1:-apply}
[[ $# -le 1 && ( "$mode" == apply || "$mode" == --verify ) ]] || exit 2
for plane in control tenant; do
  role="${plane}_migrator"
  db="healthos_$plane"
  files=(/migrations/"$plane"/*.up.sql)
  if [[ "$plane" == control ]]; then
    files+=(/modules/identity/*.up.sql /modules/auth/*.up.sql)
  fi
  declare -A by_version=()
  for file in "${files[@]}"; do
    [[ -f "$file" ]] || { echo "Missing migrations for $plane" >&2; exit 1; }
    name=$(basename "$file")
    [[ "$name" =~ ^([0-9]{4})_[a-z0-9_]+\.up\.sql$ ]] || exit 1
    version=${BASH_REMATCH[1]}
    [[ ! -v by_version[$version] ]] || { echo "Duplicate migration version $plane/$version" >&2; exit 1; }
    by_version[$version]=$file
  done
  ordered=$(printf '%s\n' "${!by_version[@]}" | LC_ALL=C sort)
  mapfile -t versions <<< "$ordered"
  # Bootstrap v1 is deliberately idempotent. A previous untracked v1 is adopted
  # only by replaying the existing bootstrap; later migrations are immutable.
  if [[ "$mode" == apply ]]; then
    db_psql "$role" "$db" "$role" --single-transaction --file="/migrations/$plane/0001_foundation.up.sql"
    db_psql "$role" "$db" "$role" --single-transaction -c "SELECT pg_advisory_xact_lock(728002); ALTER TABLE healthos.schema_migrations ADD COLUMN IF NOT EXISTS checksum text;"
  fi
  for version in "${versions[@]}"; do
    file=${by_version[$version]}
    name=$(basename "$file")
    version=$((10#$version))
    hash=$(sha256sum "$file" | cut -d ' ' -f 1)
    if [[ "$mode" == --verify ]]; then
      actual=$(db_psql "$role" "$db" "$role" -qAt -c "SELECT checksum FROM healthos.schema_migrations WHERE version=$version")
      [[ "$actual" == "$hash" ]] || { echo "Missing or changed migration: $plane/$name" >&2; exit 1; }
      continue
    fi
    # One psql session + transaction per migration, with advisory lock.
    {
      printf '%s\n' 'SELECT pg_advisory_xact_lock(728002);'
      printf "SELECT EXISTS (SELECT 1 FROM healthos.schema_migrations WHERE version=%s AND checksum IS NOT NULL AND checksum <> '%s') AS mismatch \\gset\n" "$version" "$hash"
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
