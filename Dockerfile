# syntax=docker/dockerfile:1
ARG GO_VERSION=1.26.8
FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
COPY configs ./configs
RUN go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/owner ./cmd/owner

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends chromium bubblewrap ca-certificates fonts-liberation \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 10001 --create-home browser
WORKDIR /app
COPY --from=build /out/server /app/server
COPY --from=build /out/owner /app/owner
COPY --from=build /src/configs/regions.json /app/configs/regions.json
ENV LISTEN_ADDR=0.0.0.0:8080 REGIONS_FILE=/app/configs/regions.json BROWSER_PATH=/usr/lib/chromium/chromium ACCOUNT_DATA_DIR=/home/browser/data
USER browser
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD ["/app/server", "--health-check"]
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/server"]
