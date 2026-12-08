# syntax=docker/dockerfile:1
# Conway — single static Go binary that serves the SPA (app/) + the game/auth API.
# Build context is the repo root.

# Pinned to the patch, not golang:1.26: a floating minor tag silently builds
# the shipped binary against whichever patch is cached. Raised from 1.26.6 to
# 1.26.11 on 2026-12-07, when govulncheck reported standard-library advisories
# in net/http, crypto/tls, crypto/x509 and net/textproto fixed in 1.26.9 to
# 1.26.11. Keep this in step with go-version in .github/workflows/go-pack.yml.
FROM golang:1.26.11 AS build
WORKDIR /src
# deps are vendored (vendor/ at the repo root, alongside go.mod) so the build is
# hermetic — no module proxy needed at build time (the corp TLS proxy can block
# it). The module root is the repo root; the Go packages live under server/.
COPY go.mod go.sum ./
COPY vendor/ ./vendor/
COPY server/ ./server/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -mod=vendor -trimpath -ldflags="-s -w" -o /out/conway ./server
# stage the SPA and normalize perms so the non-root runtime user can always read
# every file (Go's FileServer 403s on an unreadable file — e.g. a stray 0600).
COPY app/ /out/app
RUN chmod -R a+rX /out/app

# Minimal runtime from Docker Hub (gcr.io is blocked by the corp TLS proxy on
# the build host). The Go binary is fully static (CGO disabled), so Alpine — or
# even scratch — is enough; it makes no outbound TLS, so no CA bundle is needed.
# Runs as uid 65532 to match the pod securityContext (runAsNonRoot/fsGroup).
FROM alpine:3.20
WORKDIR /
COPY --from=build /out/conway /conway
COPY --from=build /out/app /app
ENV CONWAY_ADDR=:8741 \
    CONWAY_APP_DIR=/app \
    CONWAY_STORE=/data/store.json
EXPOSE 8741
USER 65532:65532
ENTRYPOINT ["/conway"]
