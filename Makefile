-include .env
GOLANGCI_LINT_VERSION ?= v2.15.0
ACTIONLINT_VERSION ?= v1.7.12
GOVULNCHECK_VERSION ?= v1.9.0
SHFMT_VERSION ?= v3.14.1
SVU_VERSION ?= v3.4.1
# Bump together with the GoReleaser version in the release job of ci.yml.
GORELEASER_VERSION ?= v2.18.3
GORELEASER = go run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-17s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: test
test: mod vet cover test-tz lint lint-sh check-repo release-snapshot fixtures-check fixtures-verify ## Run every check (before a PR)

.PHONY: mod
mod: ## go.mod is tidy and the modules match go.sum
	go mod tidy -diff
	go mod verify

.PHONY: vet
vet: ## go vet, the fixtures_verify build tag included
	go vet ./...
	go vet -tags fixtures_verify ./tools/anonymize

# In percent. Not "?=": the environment must not lower it. Each package of
# internal/domain needs 95% on its own (the grep in cover): the total would
# hide a domain package with few tests. The per-package run is -short: the
# scale tests already ran in the race run, which their ceilings are calibrated
# on, whose timeout is above the default 10 minutes for the same reason.
COVERAGE_MIN := 80

.PHONY: cover
cover: ## Tests with the race detector and the coverage thresholds
	go test -race -timeout 30m -shuffle=on -count=1 -cpu 1,4 -covermode=atomic -coverprofile=coverage.out ./...
	@pct=$$(go tool cover -func=coverage.out | tail -n 1 | tr -dc '0-9.'); \
	echo "coverage: $$pct% (minimum $(COVERAGE_MIN)%)"; \
	test "$${pct%.*}" -ge $(COVERAGE_MIN)
	! go test -short -cover ./internal/domain/... | grep -v -E 'coverage: (9[5-9]|100)\.[0-9]% of statements'

# Offsets that break code which assumes whole hours or at most 12 hours from
# UTC: +14:00, -3:30 with daylight saving, +5:45. -short: the scale tests
# (minutes each) already ran in cover and do not depend on the zone.
.PHONY: test-tz
test-tz: ## Domain tests in time zones with unusual UTC offsets
	TZ=Pacific/Kiritimati go test -short -shuffle=on -count=1 ./internal/domain/...
	TZ=America/St_Johns go test -short -shuffle=on -count=1 ./internal/domain/...
	TZ=Asia/Kathmandu go test -short -shuffle=on -count=1 ./internal/domain/...

.PHONY: lint
lint: ## Run golangci-lint
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

.PHONY: lint-sh
lint-sh: ## shellcheck and the shfmt format check of scripts/ (needs shellcheck installed)
	shellcheck scripts/*.sh
	go run mvdan.cc/sh/v3/cmd/shfmt@$(SHFMT_VERSION) -d -i 2 -ci scripts

.PHONY: fmt
fmt: ## Format the code and the scripts
	gofmt -s -w .
	go run mvdan.cc/sh/v3/cmd/shfmt@$(SHFMT_VERSION) -w -i 2 -ci scripts

##@ Checks

.PHONY: check-repo
check-repo: ## Repository hygiene checks and actionlint
	bash scripts/check-repo.sh
	go run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)

.PHONY: vuln
vuln: ## Known vulnerabilities in dependencies (not in "make test")
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

.PHONY: fixtures-check
fixtures-check: ## Leak scan of testdata/fixtures
	go run ./tools/anonymize --check testdata/fixtures

ANONYMIZE_SALT ?= $(HOME)/.config/photosync-dev/anonymize.key

.PHONY: fixtures-verify
fixtures-verify: ## Anonymizer check on the private materials; rebuilt fixtures equal testdata/fixtures (ANONYMIZE_IN, ANONYMIZE_SALT in .env)
	@if [ -z "$(ANONYMIZE_IN)" ]; then \
		echo "fixtures-verify: ANONYMIZE_IN not set, skipped"; \
	else \
		go test -tags fixtures_verify -count=1 -v -run 'TestFixtures' ./tools/anonymize \
			-args -anonymize.in="$(ANONYMIZE_IN)" -anonymize.salt="$(ANONYMIZE_SALT)"; \
	fi

##@ Pull requests

.PHONY: pr-title
pr-title: ## PR_TITLE follows the title convention (make pr-title PR_TITLE='...')
	bash scripts/check-pr-title.sh

##@ Documentation

# Documents copy their examples from this output, so every new command, flag
# and error case joins the list. The binary runs with an empty environment and
# a home that does not exist: the output is published, and it must not show the
# configuration file, the PHOTOSYNC_* variables or the home of the developer.
.PHONY: help-output
help-output: ## Print what a user sees from each command, exit codes included
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	go build -o "$$tmp/photosync" ./cmd/photosync || exit 1; \
	for args in "" "--help" "--lang en --help" "help version" "help verison" \
		"version" "--version" "version extra" "unknown-command" "verison" \
		"--lang en unknown-command" "--bogus" "--lang de" \
		"version --output json" "version --output yaml" "--output xml version" \
		"config" "config bogus" "config valdate" "help config bogus" \
		"config validate extra" "config validate" \
		"--config cmd/photosync/testdata/config/missing.yaml config validate" \
		"--config cmd/photosync/testdata/config/valid.yaml config validate" \
		"--config cmd/photosync/testdata/config/valid.yaml config validate --output json" \
		"--config cmd/photosync/testdata/config/valid.yaml config validate --output yaml" \
		"--config cmd/photosync/testdata/config/unknown-key.yaml config validate" \
		"--config cmd/photosync/testdata/config/removed-key.yaml config validate" \
		"--config cmd/photosync/testdata/config/bad-value.yaml config validate" \
		"--config cmd/photosync/testdata/config/syntax.yaml config validate" \
		"--config cmd/photosync/testdata/config/bad-value.yaml config validate --output json" \
		"--config cmd/photosync/testdata/config/lang-en.yaml version extra" \
		"remote" "remote bogus" "help remote auth" "remote auth" \
		"remote auth Bad/Name" "remote auth yandex extra" "remote auth yandex" \
		"remote auth yandex --output json" "remote logout yandex" \
		"remote logout yandex --output json" "--lang en remote auth yandex" \
		"--lang en remote logout yandex"; do \
		echo "\$$ photosync $$args"; \
		env -i HOME=/Users/example "$$tmp/photosync" $$args 2>&1; \
		echo "[exit $$?]"; \
		echo; \
	done

##@ Release

# BUMP=major gives 1.0.0: from 0.x the only way there.
BUMP ?= next

.PHONY: next-version
next-version: ## The version that the next merge to main releases (svu, .svu.yml; needs a tag)
	@go run github.com/caarlos0/svu/v3@$(SVU_VERSION) $(BUMP)

.PHONY: release-snapshot
# GoReleaser reads the OAuth client of a development build from its
# environment; no other target gets these values of .env.
release-snapshot: export YANDEX_CLIENT_ID := $(YANDEX_CLIENT_ID)
release-snapshot: export YANDEX_CLIENT_SECRET := $(YANDEX_CLIENT_SECRET)
release-snapshot: ## Build the release archive into dist/ without publishing
	$(GORELEASER) release --snapshot --skip=publish --clean
