# Generic image for a Go binary built on the host (CGO_ENABLED=0).
# Build context: the scenario directory. BIN: path of the binary in it.
FROM mirror.gcr.io/library/alpine:3.20
ARG BIN
COPY ${BIN} /app
# No init process on purpose: the binary is PID 1, as in Kubernetes.
ENTRYPOINT ["/app"]
