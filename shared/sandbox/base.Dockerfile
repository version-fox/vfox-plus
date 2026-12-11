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

# The base of the sandbox images of the implementations (see README.md next to
# this file): Ubuntu 26.04 with a virtual display, fonts, the Debian packaging
# tools and a pinned vfox. The build context is the shared/ directory; the
# sandbox builds it with the vfox version of the implementation and its checksum.
#
# Each step is its own layer, so that changing one input rebuilds only what
# comes after it.

# vfox, from its release, which ADD checks against the checksum before anything
# uses it. It is a stage of its own, which the step that installs it mounts, so
# that the archive is in no layer of the image.
FROM scratch AS vfox
ARG VFOX_VERSION
ARG VFOX_SHA256
ADD --checksum=sha256:${VFOX_SHA256} https://github.com/version-fox/vfox/releases/download/v${VFOX_VERSION}/vfox_${VFOX_VERSION}_linux_x86_64.tar.gz /vfox.tar.gz

FROM ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd

# An Ubuntu archive mirror such as http://mirrors.aliyun.com/ubuntu/, if the
# default archive is slow from where the image is built.
ARG UBUNTU_MIRROR=

RUN <<EOF
set -eu
if [ -n "$UBUNTU_MIRROR" ]; then
  sed -i "s#http://archive.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g; s#http://security.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g" \
    /etc/apt/sources.list.d/ubuntu.sources
fi
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
  ca-certificates curl git unzip xz-utils zip file jq patchelf binutils \
  dpkg-dev fakeroot lintian desktop-file-utils appstream \
  xvfb xauth x11-utils x11-apps dbus-x11 at-spi2-core \
  fonts-ubuntu fonts-noto-core fonts-noto-cjk fonts-noto-color-emoji
rm -rf /var/lib/apt/lists/*
EOF

# vfox, of the stage above.
ARG VFOX_VERSION
RUN --mount=type=bind,from=vfox,target=/tmp/vfox <<EOF
set -eu
tar -xzf /tmp/vfox/vfox.tar.gz -C /tmp
install -m 755 "/tmp/vfox_${VFOX_VERSION}_linux_x86_64/vfox" /usr/local/bin/vfox
rm -rf "/tmp/vfox_${VFOX_VERSION}_linux_x86_64"
EOF

# Tests run as an unprivileged user. The implementation images add their
# toolchains on top.
RUN <<EOF
set -eu
useradd --create-home --shell /bin/bash tester
install -d -o tester -g tester /home/tester/work /home/tester/.cache
EOF
WORKDIR /home/tester
