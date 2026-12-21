# SPDX-License-Identifier: Apache-2.0
# Copyright (C) 2026 s0undy
# Based on cert-manager/webhook-example, modified.

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build_deps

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
