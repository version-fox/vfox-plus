# syntax=docker/dockerfile:1
# Copyright 2026 Han Li and contributors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#   http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# The vfox-plus-gateway image: the web interface of one vfox+, served from a
# container. It is a client of vfox+, as the phone app is, and not vfox+ in a
# container: it has no vfox, no window and no display, and shows the vfox+ that
# it is paired with (package gateway, docs/en/user/gateway.md).
#
# Build from the directory mygo/, which is the build context:
#
#   docker build -f mygo/Dockerfile -t vfox-plus-gateway mygo
#
# Run it with the port mapped. It prints a link that pairs a browser with it,
# over HTTPS with a certificate of its own (and the fingerprint of it, to compare
# with what the browser shows). On its page the browser is given the pairing
# link of a vfox+, from its settings, and the gateway is paired with that.
#
#   docker run --rm -p 8080:8080 vfox-plus-gateway
#
# A volume keeps what it remembers between runs: the vfox+ it is paired with,
# its session there, and its certificate. A certificate of your own goes there
# too, as cert.pem and key.pem, which the user of the image, 10001, must be able
# to read (docs/en/user/gateway.md).
#
#   docker run --rm -p 8080:8080 -v vfox-plus-gateway:/home/vfoxplus/.config/vfox-plus-gateway vfox-plus-gateway
#
# The program takes no arguments and reads no switches. A vfox+ on the same
# computer is paired the way any other is: its pairing link holds an address of
# the computer on the network, never the loopback one, so the container needs no
# --network host.
#
# Go is the official image of the Go that mygo/go.mod asks for (a test of vfxtool keeps the two in
# step), by its digest, which Dependabot raises. It runs on the platform of the host that builds,
# linux/amd64 or linux/arm64, and cross-compiles for the platform of the image, so that one build
# serves both (docker buildx build --platform linux/amd64,linux/arm64 ...) and neither needs
# emulation. Where the proxy of the Go modules is slow, say where else to get them from:
#
#   docker build --build-arg GOPROXY=https://goproxy.cn,direct -f mygo/Dockerfile -t vfox-plus-gateway mygo

FROM --platform=$BUILDPLATFORM golang:1.27.4@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5 AS build
# The architecture of the host that builds, and that of the image.
ARG BUILDARCH
ARG TARGETARCH
# The proxy of the Go modules, if the default is slow from where the image is built.
ARG GOPROXY
# The image sets GOTOOLCHAIN=local: Go never downloads another Go than its own.
ENV CGO_ENABLED=0

WORKDIR /src
COPY . /src
# Static, with nothing of the machine in it: the image is the program and the
# certificates of the authorities, and nothing else.
RUN GOOS=linux GOARCH="${TARGETARCH:-$BUILDARCH}" go build -trimpath -ldflags "-s -w" -o /out/vfox-plus-gateway ./cmd/vfox-plus-gateway

# The directory that the gateway remembers in (HOME is /home/vfoxplus below),
# made here because the image has no shell to make it with.
RUN mkdir -p /out/home/vfoxplus/.config/vfox-plus-gateway

FROM scratch
LABEL org.opencontainers.image.title="vfox-plus-gateway" \
      org.opencontainers.image.description="The web interface of one vfox+, served from a container." \
      org.opencontainers.image.source="https://github.com/version-fox/vfox-plus" \
      org.opencontainers.image.licenses="Apache-2.0"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/vfox-plus-gateway /vfox-plus-gateway
COPY --from=build --chown=10001:10001 /out/home /home

USER 10001:10001
ENV HOME=/home/vfoxplus
VOLUME /home/vfoxplus/.config/vfox-plus-gateway
EXPOSE 8080
ENTRYPOINT ["/vfox-plus-gateway"]
