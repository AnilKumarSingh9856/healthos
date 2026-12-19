# Local only: run nonroot application containers as the secret file owner.
export HEALTHOS_UID := $(shell id -u)
export HEALTHOS_GID := $(shell id -g)
.PHONY: check dev stop status logs build db-secrets db-up db-init db-verify db-check-existing kafka-up kafka-init kafka-verify kafka-verify-restart kafka-status kafka-stop delivery-verify idp-secrets idp-up idp-verify idp-status idp-stop identity-verify
.PHONY: lint
lint:
	cd backend/go && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...

check:
	python3 -B -m unittest discover -s scripts -p 'test_*.py'
	cd backend/go && files=$$(gofmt -l cmd internal tests) && { test -z "$$files" || { echo "$$files"; exit 1; }; }
	find scripts infrastructure -type f -name '*.sh' -exec bash -ec 'for script do bash -n "$$script"; done' _ {} +
	cd backend/go && go vet ./...
	cd backend/go && go test -race ./...

.PHONY: foundation-verify health-verify
foundation-verify:
	bash scripts/foundation-verify.sh
health-verify:
	python3 scripts/verify-health.py --readiness 200 --docs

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
dev: db-init idp-up
	bash scripts/api-up.sh
stop:
	docker compose --profile events --profile identity stop
status:
	docker compose --profile events --profile identity ps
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

# Explicit opt-in identity provider, synthetic development only.
idp-secrets: db-secrets
	bash scripts/idp-secrets.sh
idp-up: db-up idp-secrets
	bash scripts/idp-up.sh
idp-verify:
	bash scripts/idp-verify.sh
identity-verify: dev
	bash scripts/identity-verify.sh
idp-status:
	docker compose --profile identity ps zitadel zitadel-login zitadel-proxy
idp-stop:
	docker compose --profile identity stop zitadel-proxy zitadel-login zitadel

# Explicit local development maintenance: at most 500 old inactive sessions.
.PHONY: identity-cleanup
identity-cleanup:
	docker compose exec -T api /healthos-api identity-cleanup
