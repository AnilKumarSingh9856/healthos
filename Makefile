.PHONY: check dev stop status logs build db-secrets db-up db-init db-verify db-check-existing
check:
	cd backend/go && test -z "$$(gofmt -l cmd internal)"
	cd backend/go && go vet ./...
	cd backend/go && go test -race ./...
build:
	docker compose build
db-secrets:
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
	docker compose stop
status:
	docker compose ps
logs:
	docker compose logs -f api
