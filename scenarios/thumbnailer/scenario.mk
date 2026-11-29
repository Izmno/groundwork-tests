# MinIO has no image on mirror.gcr.io and Docker Hub no longer serves
# minio/minio, so build the server from Go source like Toxiproxy.
MINIO_VERSION ?= v0.0.0-20260212201848-7aac2a2c5b7c

$(SDIR)/bin/minio:
	mkdir -p $(SDIR)/bin
	cd $(SDIR) && GOBIN=$(CURDIR)/$(SDIR)/bin CGO_ENABLED=0 go install github.com/minio/minio@$(MINIO_VERSION)

EXTRA_BINS += $(SDIR)/bin/minio
