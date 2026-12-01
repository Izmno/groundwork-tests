# Usage: make <target> S=<scenario>   (scenario directory under scenarios/)
SHELL := bash
S ?= canary
SDIR := scenarios/$(S)
TOXIPROXY_VERSION ?= v2.12.0
GO_BUILD := CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath
# Run output (check results, logs, report, zip). Git-ignored, never committed.
OUT ?= $(CURDIR)/out/$(S)
CHECK_TIMEOUT ?= 120m

.PHONY: help build toxiproxy docs up down check logs package clean-run vet test

# A scenario can add host-built third-party binaries (e.g. MinIO) by defining
# EXTRA_BINS and their rules in scenarios/<name>/scenario.mk.
EXTRA_BINS :=
-include $(SDIR)/scenario.mk

help:
	@echo "make build S=<scenario>     build every cmd/* binary and toxiproxy into $(SDIR)/bin"
	@echo "make docs S=<scenario>      regenerate CONFIG.md and .env.example for each binary"
	@echo "make up S=<scenario>        start the stack"
	@echo "make check S=<scenario>     run the e2e checks (RUN=<regex> to select); results and logs go to out/<scenario>/"
	@echo "make logs S=<scenario>      save the stack's container logs to out/<scenario>/logs/ (after GWT_KEEP=1 make check)"
	@echo "make package S=<scenario>   zip the generated code and out/<scenario>/ into out/<date>-<scenario>-<groundwork>.zip"
	@echo "make clean-run S=<scenario> delete generated code and run output so a fresh run starts empty"
	@echo "make down S=<scenario>      remove the stack"
	@echo "make vet / make test        go vet and unit tests for every module"

$(SDIR)/bin/toxiproxy-server:
	mkdir -p $(SDIR)/bin
	cd $(SDIR) && GOBIN=$(CURDIR)/$(SDIR)/bin CGO_ENABLED=0 go install github.com/Shopify/toxiproxy/v2/cmd/server@$(TOXIPROXY_VERSION)
	mv $(SDIR)/bin/server $(SDIR)/bin/toxiproxy-server

toxiproxy: $(SDIR)/bin/toxiproxy-server

build: toxiproxy $(EXTRA_BINS)
	cd $(SDIR) && for d in cmd/*/; do n=$$(basename $$d); $(GO_BUILD) -o bin/$$n ./$$d || exit 1; done

docs: build
	cd $(SDIR) && for d in cmd/*/; do n=$$(basename $$d); ./bin/$$n config markdown > $$d/CONFIG.md && ./bin/$$n config dotenv > $$d/.env.example || exit 1; done

up: build
	cd $(SDIR) && docker compose up -d --build

down:
	cd $(SDIR) && docker compose down -v --remove-orphans -t 1

RUN ?= .
check: build
	mkdir -p $(OUT)/logs
	cd $(SDIR)/checks && GWT_OUT=$(OUT) go test -tags e2e -count=1 -timeout $(CHECK_TIMEOUT) -v -run '$(RUN)' . 2>&1 \
		| tee $(OUT)/logs/go-test.log; exit $${PIPESTATUS[0]}

logs:
	mkdir -p $(OUT)/logs
	cd $(SDIR) && docker compose logs --no-color --timestamps > $(OUT)/logs/compose.log 2>&1 || true

package:
	OUT=$(OUT) python3 scripts/package-run.py $(S)

# git clean -X removes only ignored files, so hand-written fixtures under
# cmd/ (the canary, partner-fake) stay.
clean-run:
	git clean -fdXq -- $(SDIR)/cmd $(SDIR)/internal $(SDIR)/FINDINGS.md $(SDIR)/LEDGER.md $(SDIR)/VERDICT.md
	git checkout -- $(SDIR)/go.mod $(SDIR)/go.sum
	if [ -d "out/$(S)" ]; then find "out/$(S)" -delete; fi

MODULES := $(shell find . -name go.mod -not -path './.git/*' -not -path './out/*' -exec dirname {} \;)

vet:
	@for m in $(MODULES); do echo "== $$m"; (cd $$m && go vet -tags e2e ./...) || exit 1; done

test:
	@# A scenario module without generated code has only e2e-tagged packages.
	@for m in $(MODULES); do echo "== $$m"; (cd $$m && if [ -z "$$(go list ./... 2>/dev/null)" ]; then echo "no packages"; else go test ./...; fi) || exit 1; done
