# syntax=docker/dockerfile:1
#
# Best Encryption Bot - minimal container image.
#
# Stage 1 builds a fully static binary (Go + C++ via cgo, musl).
# Stage 2 is an empty "scratch" image with only the binary and CA
# certificates (needed for HTTPS to api.telegram.org). No shell, no package
# manager, runs as an unprivileged user.
#
# Build:   docker build -t bestencryptionbot .
# Run:     docker run -d --env-file .env --read-only --restart unless-stopped bestencryptionbot
# Or use docker-compose.yml.
#
# Multi-arch (amd64 + arm64):
#   docker buildx build --platform linux/amd64,linux/arm64 -t <registry>/bestencryptionbot .

ARG GO_VERSION=1.26

FROM golang:${GO_VERSION}-alpine AS build

RUN apk add --no-cache build-base ca-certificates

WORKDIR /src

# Download dependencies first so they are cached between builds.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# netgo/osusergo: pure-Go DNS and user lookup, so the static binary does not
# depend on libc resolver files.
RUN CGO_ENABLED=1 go build \
        -trimpath \
        -tags netgo,osusergo \
        -ldflags "-s -w -extldflags=-static" \
        -o /out/bestencryptionbot \
        ./cmd/bestencryptionbot

FROM scratch

COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/bestencryptionbot /bestencryptionbot

# "nobody" - the bot needs no privileges and no writable filesystem.
USER 65534:65534

ENTRYPOINT ["/bestencryptionbot"]
