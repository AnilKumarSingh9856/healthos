ARG GO_IMAGE=golang:1.27.5-bookworm
FROM ${GO_IMAGE} AS build
WORKDIR /src
ENV GOTOOLCHAIN=local
COPY go.mod ./
COPY go.sum ./
COPY cmd ./cmd
COPY internal ./internal
COPY tests ./tests
RUN test "$(go version | cut -d ' ' -f 3)" = go1.27.5 && go mod download && go mod verify && go vet ./... && go test ./...
RUN CGO_ENABLED=0 go build -trimpath -o /healthos-api ./cmd/api
FROM scratch
COPY --from=build /healthos-api /healthos-api
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/healthos-api"]
