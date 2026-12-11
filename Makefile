# Local only: run nonroot application containers as the secret file owner.
export HEALTHOS_UID := $(shell id -u)
export HEALTHOS_GID := $(shell id -g)
.PHONY: check dev stop status logs build db-secrets db-up db-init db-verify db-check-existing kafka-up kafka-init kafka-verify kafka-verify-restart kafka-status kafka-stop delivery-verify
check:
	cd backend/go && test -z "$$(gofmt -l cmd internal)"
	cd backend/go && go vet ./...
	cd backend/go && go test -race ./...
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
dev: db-init
	docker compose up -d --build api
stop:
	docker compose --profile events stop
status:
	docker compose --profile events ps
logs:
	docker compose logs -f api

# Explicit opt-in: the broker consumes ~2 GiB of container memory budget.
kafka-up:
	docker compose --profile events up -d --wait --wait-timeout 240 kafka
kafka-init: kafka-up
	bash scripts/kafka-smoke.sh init
kafka-verify: kafka-up
	bash scripts/kafka-smoke.sh verify
kafka-verify-restart: kafka-up
	bash scripts/kafka-smoke.sh verify-restart
kafka-status:
	docker compose --profile events ps kafka
kafka-stop:
	docker compose --profile events stop kafka

delivery-verify: db-init kafka-up
	bash scripts/delivery-verify.sh
