# syntax=docker/dockerfile:1

ARG APP_WEB_PLATFORM=linux/amd64

FROM node:22-bookworm-slim AS web-builder

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

# The app for the browser, served at /m/. Its output is the same for every target platform, so
# it is built once and never emulated in a multi-arch build. On an arm64 host pass
# --build-arg APP_WEB_PLATFORM=linux/arm64.
FROM --platform=${APP_WEB_PLATFORM} debian:bookworm-slim AS app-web-builder

ARG FLUTTER_VERSION=3.50.3
ARG FLUTTER_COMMIT=493b58a7f990b9f69491a0116208c713946ece77

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl git unzip xz-utils \
    && rm -rf /var/lib/apt/lists/*
RUN git clone --depth 1 --branch "${FLUTTER_VERSION}" https://github.com/flutter/flutter.git /opt/flutter \
    && test "$(git -C /opt/flutter rev-parse HEAD)" = "${FLUTTER_COMMIT}"
# Flutter unpacks archives as root; their owner ids may not exist in the build container.
ENV PATH="/opt/flutter/bin:${PATH}" TAR_OPTIONS=--no-same-owner
RUN flutter config --no-analytics && flutter precache --web

WORKDIR /src
COPY mobile/ ./mobile/
RUN ./mobile/tool/build_server_web.sh

FROM golang:1.26-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web-builder /src/web/dist ./web/dist
COPY --from=app-web-builder /src/web/dist/m ./web/dist/m

ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/omerta \
    ./cmd/omerta

# Create writable data directory owned by nonroot (65532:65532)
RUN mkdir -p /data && chown 65532:65532 /data

FROM gcr.io/distroless/static-debian12:nonroot

LABEL org.opencontainers.image.title="Omerta" \
      org.opencontainers.image.description="Self-hosted, privacy-first Open Banking hub and personal finance engine" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

COPY --from=builder /out/omerta /usr/local/bin/omerta
COPY --from=builder --chown=65532:65532 /data /data

USER 65532:65532

ENV OMERTA_LISTEN_ADDR=0.0.0.0:8080 \
    OMERTA_DB_DRIVER=sqlite \
    OMERTA_DB_DSN=/data/omerta.db

EXPOSE 8080
VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/omerta"]
CMD ["serve"]
