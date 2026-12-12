.PHONY: dev test build generate seed-perf seed-demo screenshots screenshots-headed e2e e2e-ui lint fmt clean

# Minimum statement coverage enforced by GoShip (keep in sync with .github/workflows/ci.yml)
MIN_COVERAGE ?= 60

# Internal packages under test, excluding test-only helpers that would
# otherwise be reported as 0% coverage noise.
TEST_PACKAGES = $(shell go list ./internal/... | grep -v '/testutil$$' | paste -sd, -)

## Format all Go source files
fmt:
	gofmt -w .

## Run the linters GoShip does not cover: staticcheck and deadcode
lint:
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
	go run golang.org/x/tools/cmd/deadcode@v0.50.0 -test ./...

## Regenerate OpenAPI spec from handler annotations
generate:
	go install github.com/swaggo/swag/cmd/swag@v1.16.6
	swag init -g cmd/server/main.go -o docs --parseInternal

## Seed database with synthetic data (100 tables × 20 columns × 1000 rows)
seed-perf:
	go run ./cmd/seed_perf

## Seed e2e database with 6 curated demo workspaces for marketing screenshots
seed-demo:
	go clean -cache
	go run ./cmd/seed_demo

## Regenerate demo screenshots: clean → seed → start servers → capture PNGs into screenshots/
screenshots:
	rm -rf e2e/e2e-data screenshots
	go clean -cache
	go run ./cmd/seed_demo
	cd e2e && pnpm install && pnpm exec playwright install chromium && pnpm exec playwright test --config screenshots.config.ts

## Same as screenshots but with the browser window visible
screenshots-headed:
	rm -rf e2e/e2e-data screenshots
	go clean -cache
	go run ./cmd/seed_demo
	cd e2e && pnpm install && pnpm exec playwright install chromium && pnpm exec playwright test --config screenshots.config.ts --headed

## Run Playwright e2e smoke tests (installs deps on first run)
e2e:
	rm -rf e2e/e2e-data
	cd e2e && pnpm install && pnpm exec playwright install chromium && pnpm test

## Run Playwright e2e tests with frontend coverage → coverage/lcov.info
e2e-coverage:
	rm -rf e2e/e2e-data coverage
	cd e2e && pnpm install && pnpm exec playwright install chromium && COVERAGE=1 pnpm test

## Open Playwright interactive UI (servers start automatically, reused if already running)
e2e-ui:
	cd e2e && pnpm install && pnpm exec playwright install chromium && pnpm test:ui

## Start backend (with live reload via air) and frontend in development mode
dev:
	invincible

## Run Go checks and tests via GoShip with a statement coverage gate and reports in reports/
test:
	go tool goship --packages $(TEST_PACKAGES) --checks gofmt,vet,tidy --min-coverage $(MIN_COVERAGE) --gotest-count=1

## Build Go binary and Vue production bundle
build: generate
	go build -o bin/degubase ./cmd/server
	cd ui && pnpm run build

## Drop and recreate the local database (next server start rebuilds from schema)
db-reset:
	rm -f degubase.db degubase.db-shm degubase.db-wal

## Remove build artifacts and local database
clean:
	rm -rf bin ui/dist degubase.db degubase.db-shm degubase.db-wal reports
