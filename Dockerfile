# syntax=docker/dockerfile:1

FROM node:22-bookworm-slim AS web-builder

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

FROM golang:1.26-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web-builder /src/web/dist ./web/dist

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
