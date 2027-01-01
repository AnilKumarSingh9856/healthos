# Local only: run nonroot application containers as the secret file owner.
export HEALTHOS_UID := $(shell id -u)
export HEALTHOS_GID := $(shell id -g)
.PHONY: lint check dev stop logs status build db-secrets db-up db-init db-verify db-check-existing auth-maintenance
lint:
	cd backend/go && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...
	cd backend/go && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run --build-tags authfixture ./internal/modules/auth/internal/adapters/postgres
	cd backend/go && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run --build-tags identityfixture ./internal/modules/identity/internal/adapters/postgres

check:
	cd backend/go && files=$$(gofmt -l cmd internal tests) && { test -z "$$files" || { echo "$$files"; exit 1; }; }
	find scripts infrastructure -type f -name '*.sh' -exec bash -ec 'for script do bash -n "$$script"; done' _ {} +
	cd backend/go && go vet ./...
	cd backend/go && go test -race ./...

.PHONY: foundation-verify health-verify
foundation-verify:
	bash scripts/foundation-verify.sh
health-verify:
	python3 scripts/verify-health.py --readiness 200

build:
	docker compose build
db-secrets:
	test "$(HEALTHOS_UID)" != 0
	bash scripts/dev-secrets.sh
db-up: db-secrets
	docker compose up -d --wait --wait-timeout 120 postgres
db-init: db-up
	docker compose run --rm --no-deps db-provision
	docker compose run --rm --no-deps db-migrate
db-verify: db-init
	docker compose run --rm --no-deps db-migrate --verify
	docker compose run --rm --no-deps db-verify
db-check-existing: db-up
	docker compose run --rm --no-deps db-migrate --verify
	docker compose run --rm --no-deps db-verify
auth-maintenance:
	docker compose run --rm --no-deps --entrypoint /healthos-api api auth-maintenance
dev: db-init
	docker compose up -d --build --wait api
stop:
	docker compose stop
status:
	docker compose ps
logs:
	docker compose logs -f api
