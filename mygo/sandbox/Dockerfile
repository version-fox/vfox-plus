# syntax=docker/dockerfile:1
# check=skip=InvalidDefaultArgInFrom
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

# The sandbox of the mygo implementation: the shared base image (see
# shared/sandbox) with GTK 4, which mygo loads at run time (the application needs
# no development files and no C compiler), and a pinned Go and golangci-lint. As
# on the runners of CI, nothing is added for a GPU (no driver of Vulkan): mygo
# draws on the processor, and has GTK draw with Cairo.
# The C compiler is only there for the race detector of the unit tests. There is
# no desktop here: the pictures of the documentation are taken as Ubuntu 26.04
# draws a window, in the GNOME Shell of shared/sandbox/gnome.Dockerfile, and this
# image only builds what they are taken with. Build and use it through
# `vfxtool sandbox`, which names the base image that it built.
#
# Go and golangci-lint are copied from their official images, by digest, which
# Dependabot raises: the Go that mygo/go.mod asks for, and the golangci-lint of
# GOLANGCI_LINT_VERSION of ../versions.env, the program of its release, which runs
# as a tool and is linked into nothing (GPL-3.0). A test of vfxtool keeps them in
# step with those files.
#
# Each step is its own layer, so that changing one input rebuilds only what
# comes after it.
ARG BASE_IMAGE
FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS go
FROM golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93 AS golangci-lint

FROM ${BASE_IMAGE}

ARG UBUNTU_MIRROR=

RUN <<EOF
set -eu
if [ -n "$UBUNTU_MIRROR" ]; then
  sed -i "s#http://archive.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g; s#http://security.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g" \
    /etc/apt/sources.list.d/ubuntu.sources
fi
apt-get -o Acquire::Retries=5 update
DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
  libgtk-4-1 fontconfig \
  gcc libc6-dev
rm -rf /var/lib/apt/lists/*
EOF

COPY --from=go /usr/local/go /opt/go
COPY --from=golangci-lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint
RUN install -d -o tester -g tester /home/tester/go /home/tester/go/pkg/mod /home/tester/.cache/go-build /home/tester/.cache/vfox-plus

# GOTOOLCHAIN=local: never download another Go than the pinned one.
ENV PATH=/opt/go/bin:/home/tester/go/bin:$PATH \
    GOPATH=/home/tester/go \
    GOTOOLCHAIN=local
