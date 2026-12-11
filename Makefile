.PHONY: check dev stop status logs build
check:
	cd backend/go && test -z "$$(gofmt -l cmd internal)"
	cd backend/go && go vet ./...
	cd backend/go && go test -race ./...
build:
	docker compose build
dev:
	docker compose up -d --build
stop:
	docker compose stop
status:
	docker compose ps
logs:
	docker compose logs -f api
