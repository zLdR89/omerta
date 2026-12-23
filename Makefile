BINARY := bin/omerta
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all web-install web-check web-build app-web-build site-install site-check site-app-demo site-build site-verify build build-static run demo demo-reset test vet lint security gitleaks check clean docker-build

all: check build

web-install:
	cd web && npm ci

web-check:
	cd web && npx tsc --noEmit && npm test

web-build:
	cd web && npm run build

# The app for the browser, served at /m/ (needs Flutter; without it the server answers 404 there).
# Run it after web-build, which empties web/dist/.
app-web-build:
	./mobile/tool/build_server_web.sh

site-install:
	cd site && npm ci

site-check:
	cd site && npm audit --audit-level=moderate && npx tsc --noEmit

# Build the self-hosted Flutter Web interactive demo into site/public/app-demo/ (zero external CDN calls).
site-app-demo:
	./mobile/tool/build_web_demo.sh

# Static landing page -> site/dist/ (+ zero third-party URL privacy gate).
site-build:
	cd site && npm run build && npm run check:privacy

# Headless Chromium DOM/visual verification of site/dist/ (requires a local Chromium; see site/README.md).
site-verify: site-build
	cd site && npm run verify:dom

build: web-build
	@mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/omerta

build-static: web-build
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/omerta

run:
	go run ./cmd/omerta serve

demo: build
	$(BINARY) demo --addr 127.0.0.1:8081 --db ./demo-data/omerta-demo.db

demo-reset: build
	rm -f ./demo-data/omerta-demo.db ./demo-data/omerta-demo.db-shm ./demo-data/omerta-demo.db-wal
	$(BINARY) seed-demo --db ./demo-data/omerta-demo.db

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

lint: vet
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; else echo "golangci-lint not installed; skipped"; fi

gitleaks:
	gitleaks detect --source . --config .gitleaks.toml --no-git

security: gitleaks
	cd web && npm audit --audit-level=high
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
	go run github.com/securego/gosec/v2/cmd/gosec@latest -exclude-generated ./...

check: web-check web-build vet test gitleaks

clean:
	rm -rf bin dist coverage.out web/dist/* site/dist

docker-build:
	docker build -t omerta:local .
