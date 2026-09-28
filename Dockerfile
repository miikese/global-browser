# syntax=docker/dockerfile:1
ARG GO_VERSION=1.27.1
FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
COPY configs ./configs
RUN go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# The mock needs no shell, Chromium, credentials or writable runtime filesystem.
FROM scratch
WORKDIR /app
COPY --from=build /out/server /app/server
COPY --from=build /src/configs/regions.json /app/configs/regions.json
ENV LISTEN_ADDR=0.0.0.0:8080 REGIONS_FILE=/app/configs/regions.json
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/server"]
