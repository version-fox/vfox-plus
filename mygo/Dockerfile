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
# The toolchain defaults to mygo/versions.env; keep them in sync. Go runs on the
# platform of the host that builds, linux/amd64 or linux/arm64, and
# cross-compiles for the platform of the image, so that one build serves both
# (docker buildx build --platform linux/amd64,linux/arm64 ...) and neither needs
# emulation. The images of the arm64 archive of Ubuntu are on ports.ubuntu.com.
# Where the archive of Ubuntu or the proxy of the Go modules is slow, say where
# else to get them from (UBUNTU_MIRROR is a mirror of the archive of the host:
# on arm64, one of ubuntu-ports):
#
#   docker build --build-arg UBUNTU_MIRROR=http://mirrors.aliyun.com/ubuntu/ \
#     --build-arg GOPROXY=https://goproxy.cn,direct -f mygo/Dockerfile -t vfox-plus-gateway mygo

ARG GO_VERSION=1.27.4
ARG GO_SHA256=7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840
ARG GO_SHA256_ARM64=3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92

FROM --platform=$BUILDPLATFORM ubuntu:26.04 AS build
ARG GO_VERSION
ARG GO_SHA256
ARG GO_SHA256_ARM64
# The architecture of the host that builds, and that of the image.
ARG BUILDARCH
ARG TARGETARCH
# A mirror of the Ubuntu archive of the host, such as http://mirrors.aliyun.com/ubuntu/
# (ubuntu-ports on arm64), and the proxy of the Go modules, if the defaults are slow
# from where the image is built.
ARG UBUNTU_MIRROR=
ARG GOPROXY

# Go for the host that builds, verified against the published checksum of the archive.
RUN <<EOF
set -eu
case "$BUILDARCH" in
  amd64) checksum="$GO_SHA256" ;;
  arm64) checksum="$GO_SHA256_ARM64" ;;
  *) echo "the gateway is built on linux/amd64 or linux/arm64, not linux/$BUILDARCH" >&2; exit 1 ;;
esac
if [ -n "$UBUNTU_MIRROR" ]; then
  # The mirror of the archive of the architecture of the host: archive.ubuntu.com serves amd64,
  # ports.ubuntu.com the others.
  sed -i "s#http://archive.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g; s#http://security.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g; s#http://ports.ubuntu.com/ubuntu-ports/#$UBUNTU_MIRROR#g" \
    /etc/apt/sources.list.d/ubuntu.sources
fi
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates curl
rm -rf /var/lib/apt/lists/*
# Go publishes the same archive on go.dev and dl.google.com; take the other
# when one of them is slow, and let the checksum below judge the bytes.
# IPv4: a container with a broken IPv6 route must not fail the build.
curl -4 -fsSL --retry 5 --retry-all-errors -o /tmp/go.tar.gz \
    "https://go.dev/dl/go$GO_VERSION.linux-$BUILDARCH.tar.gz" ||
  curl -4 -fsSL --retry 5 --retry-all-errors -o /tmp/go.tar.gz \
    "https://dl.google.com/go/go$GO_VERSION.linux-$BUILDARCH.tar.gz"
echo "$checksum  /tmp/go.tar.gz" | sha256sum --check --strict -
tar -xzf /tmp/go.tar.gz -C /opt
rm /tmp/go.tar.gz
EOF
ENV PATH=/opt/go/bin:$PATH \
    GOTOOLCHAIN=local \
    CGO_ENABLED=0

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
