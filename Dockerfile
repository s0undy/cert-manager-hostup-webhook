# SPDX-License-Identifier: Apache-2.0
# Copyright (C) 2026 s0undy
# Based on cert-manager/webhook-example, modified.

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:0b07b382df676c9676f48b3a675e0bf1b7fdd9b99d359351f2358fe9244d6eeb AS build_deps

WORKDIR /workspace

COPY go.mod .
COPY go.sum .

RUN go mod download

FROM build_deps AS build

COPY . .

ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o webhook -ldflags '-w -extldflags "-static"' .

FROM scratch

# Links the image to the GitHub mirror when it is pushed to ghcr.io, so the
# package there is attached to the repository.
LABEL org.opencontainers.image.source=https://github.com/s0undy/cert-manager-hostup-webhook

# Copied rather than installed: a RUN step here would need emulation when
# cross-building, and the CI runners have none.
COPY --from=build_deps /etc/ssl/certs/ca-certificates.crt \
	/etc/ssl/certs/ca-certificates.crt

COPY --from=build /workspace/webhook /usr/local/bin/webhook

USER 65532:65532

ENTRYPOINT ["webhook"]
