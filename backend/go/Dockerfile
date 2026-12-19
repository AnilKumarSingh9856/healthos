ARG GO_IMAGE=golang:1.27.5-bookworm
FROM ${GO_IMAGE} AS swagger
# Serve the pinned distribution locally. Keep the upstream license and notices.
ADD --checksum=sha256:685a2b38b5d6eab2dbc096a8596db11cc7409cdb671d2e3bec8f9b017d0d566b https://registry.npmjs.org/swagger-ui-dist/-/swagger-ui-dist-5.36.0.tgz /swagger.tgz
RUN mkdir /docs && tar -xzf /swagger.tgz -C /docs --strip-components=1 \
    package/swagger-ui.css package/swagger-ui-bundle.js package/swagger-ui-bundle.js.LICENSE.txt \
    package/LICENSE package/NOTICE

FROM ${GO_IMAGE} AS build
WORKDIR /src
ENV GOTOOLCHAIN=local
COPY go.mod ./
COPY go.sum ./
COPY cmd ./cmd
COPY internal ./internal
RUN test "$(go version | cut -d ' ' -f 3)" = go1.27.5 && go mod download && go mod verify && go vet ./... && go test ./...
RUN CGO_ENABLED=0 go build -trimpath -o /healthos-api ./cmd/api && CGO_ENABLED=0 go build -trimpath -o /healthos-worker ./cmd/worker
FROM scratch
COPY --from=swagger /docs /docs
COPY internal/platform/httpserver/docs/ /docs/
COPY --from=build /healthos-api /healthos-api
COPY --from=build /healthos-worker /healthos-worker
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/healthos-api"]
