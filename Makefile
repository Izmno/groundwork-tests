# Usage: make <target> S=<scenario>   (scenario directory under scenarios/)
S ?= canary
SDIR := scenarios/$(S)
TOXIPROXY_VERSION ?= v2.12.0
GO_BUILD := CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath

.PHONY: help build toxiproxy docs up down check vet test

# A scenario can add host-built third-party binaries (e.g. MinIO) by defining
# EXTRA_BINS and their rules in scenarios/<name>/scenario.mk.
EXTRA_BINS :=
-include $(SDIR)/scenario.mk

help:
	@echo "make build S=<scenario>   build every cmd/* binary and toxiproxy into $(SDIR)/bin"
	@echo "make docs S=<scenario>    regenerate CONFIG.md and .env.example for each binary"
	@echo "make up S=<scenario>      start the stack"
	@echo "make check S=<scenario>   run the e2e checks (RUN=<regex> to select) and write runs/<date>-<scenario>.md"
	@echo "make down S=<scenario>    remove the stack"
	@echo "make vet / make test      go vet and unit tests for every module"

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
	cd $(SDIR)/checks && go test -tags e2e -count=1 -timeout 60m -v -run '$(RUN)' .

MODULES := $(shell find . -name go.mod -not -path './.git/*' -exec dirname {} \;)

vet:
	@for m in $(MODULES); do echo "== $$m"; (cd $$m && go vet -tags e2e ./...) || exit 1; done

test:
	@for m in $(MODULES); do echo "== $$m"; (cd $$m && go test ./...) || exit 1; done
