ARG GO_IMAGE=golang:1.27.5-bookworm
FROM ${GO_IMAGE} AS build
WORKDIR /src
ENV GOTOOLCHAIN=local
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
# Temporary bootstrap: lock files must be generated and reviewed before staging.
RUN test "$(go version | cut -d ' ' -f 3)" = go1.27.5 && go mod tidy && go mod verify && go vet ./... && go test ./...
RUN CGO_ENABLED=0 go build -trimpath -o /healthos-api ./cmd/api && CGO_ENABLED=0 go build -trimpath -o /healthos-worker ./cmd/worker
FROM scratch
COPY --from=build /healthos-api /healthos-api
COPY --from=build /healthos-worker /healthos-worker
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/healthos-api"]
