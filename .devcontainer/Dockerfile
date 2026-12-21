# syntax=docker/dockerfile:1
# check=skip=FromPlatformFlagConstDisallowed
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

# The development container (docs/en/dev/environment.md#the-dev-container):
# Ubuntu 26.04 with what CI installs to build, test and package the application,
# the pinned vfox of the end-to-end tests against the real vfox, and what the
# phone app needs to build (the mygo CLI, a JDK and the Android SDK, but no emulator).
#
# It is built on the Ubuntu 26.04 image of the dev containers
# (mcr.microsoft.com/devcontainers/base), by digest, which Dependabot raises: it has
# the user vscode (1000, who may use sudo without a password, as editors expect), a
# locale of UTF-8, and the tools of a shell that works in a repository (git, curl,
# jq, less, nano, the OpenSSH client, unzip, xz and zip).
#
# Every version is the one of CI and the sandbox. Go and golangci-lint are copied
# from their official images by digest, which Dependabot raises: the Go that
# mygo/go.mod asks for, and the golangci-lint of GOLANGCI_LINT_VERSION of
# mygo/versions.env. vfox is VFOX_VERSION of mygo/versions.env, with its checksum,
# repeated below as the defaults of the build arguments of the download, which needs
# them before a step can read a file: a test of vfxtool keeps these in step with
# those files. The steps read the versions of the phone app from
# mygo/phone/versions.env. The build context is the root of the repository, which
# Dockerfile.dockerignore reduces to that file. Each step is its own layer, so that
# changing one input rebuilds only what comes after it.
#
# What the user changes is under /home/vscode (the module cache of Go, the
# home of Gradle); the tools are not the user's to change, so a change of the
# user's uid (updateRemoteUserUID) has only the home to chown.

# x86-64 only, as the archives that the versions files pin are. On another host,
# Docker runs the image under emulation.
FROM --platform=linux/amd64 golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS go
FROM --platform=linux/amd64 golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93 AS golangci-lint

# vfox, the VFOX_VERSION of mygo/versions.env, from its release, which ADD checks
# against VFOX_SHA256 before anything uses it. It is a stage of its own, which the
# step that installs it mounts, so that the archive is in no layer of the image.
FROM scratch AS vfox
ARG VFOX_VERSION=1.1.1
ARG VFOX_SHA256=d8a103937b0f883d1ea629da7554e5761b2f55445bb4eccdfebb31f1c1cde159
ADD --checksum=sha256:${VFOX_SHA256} https://github.com/version-fox/vfox/releases/download/v${VFOX_VERSION}/vfox_${VFOX_VERSION}_linux_x86_64.tar.gz /vfox.tar.gz

FROM --platform=linux/amd64 mcr.microsoft.com/devcontainers/base:ubuntu26.04@sha256:e15941f70f26542ef9b0ef4bb64f88b8ecdfe8c3372e730ab6e405792805e742

# An Ubuntu archive mirror such as http://mirrors.aliyun.com/ubuntu/, if the
# default archive is slow from where the image is built (the build argument
# that devcontainer.json fills from SANDBOX_UBUNTU_MIRROR).
ARG UBUNTU_MIRROR=

# The packages of LINUX_PACKAGES in .github/workflows/mygo.yml (a C compiler
# for the race detector, GTK 4 and the fonts that the application loads, a
# virtual display, lintian and desktop-file-utils for the .deb), and file, the
# one tool of a shell in a repository that the base does not have.
RUN <<EOF
set -eu
if [ -n "$UBUNTU_MIRROR" ]; then
  sed -i "s#http://archive.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g; s#http://security.ubuntu.com/ubuntu/#$UBUNTU_MIRROR#g" \
    /etc/apt/sources.list.d/ubuntu.sources
fi
apt-get -o Acquire::Retries=5 update
DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
  build-essential libgtk-4-1 fontconfig fonts-ubuntu fonts-noto-cjk \
  xvfb xauth dbus-x11 lintian desktop-file-utils file
rm -rf /var/lib/apt/lists/*
EOF

# The directories where the volumes of devcontainer.json mount, in the home of the
# user of the base.
RUN install -d -o vscode -g vscode /home/vscode/go /home/vscode/.gradle

# The Android SDK. The JDK is the one of JAVA_VERSION (CI uses Temurin, another
# build of OpenJDK; the Ubuntu archive has this one, with its updates). The packages
# are the ones that the build uses, the NDK included, so that the first build downloads
# none: Gradle asks for the build tools of ANDROID_GRADLE_BUILD_TOOLS as well, and would
# else download them in the middle of the first build.
#
# The Android CLI (android), which Google ships in the place of the deprecated
# sdkmanager, installs them: the CLI of ANDROID_CLI_VERSION, checked against
# ANDROID_CLI_SHA256. It sends usage data to Google (play.google.com) unless it is given
# --no-metrics, which is in the ~/.androidrc of root and of vscode, whose flags the CLI
# adds to every run. The step fails when the CLI collected usage data all the same (its
# analytics in ~/.android/cli), and removes what the CLI unpacked for root there. The
# CLI ends with 0 for a package that it does not have, so the step checks that each one
# is there. ANDROID_CLI_BIN names the CLI to the sdkmanager of command-line tools that a
# person installs, which would else download the latest CLI at its first run.
#
# The SDK belongs to the group androidsdk, which vscode is in and which may write it, so
# that a person in the container installs more of it (android sdk install). A group, and
# not vscode itself: devcontainer gives vscode the UID of the person on a Linux host
# (updateRemoteUserUID), and changes the owner of nothing outside the home directory.
# The CLI unpacks the files that run (the clang of the NDK, aapt2, apksigner) without
# the right of other users to run them, so the last steps give every user the right to
# run what its owner can, and check that the user of the container can run the tools
# that the build starts: a file that cannot be run shows up in the build as "cgo: C
# compiler not found: permission denied", far from its cause.
ENV ANDROID_HOME=/opt/android-sdk \
    ANDROID_CLI_BIN=/opt/android-cli/android-cli
RUN --mount=type=bind,source=mygo/phone/versions.env,target=/tmp/android.env <<EOF
set -eu
. /tmp/android.env
test -n "$JAVA_VERSION"
test -n "$ANDROID_CLI_VERSION"
test -n "$ANDROID_CLI_SHA256"
test -n "$ANDROID_SDK_PLATFORM"
test -n "$ANDROID_SDK_BUILD_TOOLS"
test -n "$ANDROID_NDK_VERSION"
test -n "$ANDROID_GRADLE_BUILD_TOOLS"
apt-get -o Acquire::Retries=5 update
DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends "openjdk-$JAVA_VERSION-jdk-headless"
rm -rf /var/lib/apt/lists/*
mkdir -p "$(dirname "$ANDROID_CLI_BIN")" "$ANDROID_HOME"
curl -fsSL --retry 5 --retry-all-errors -o "$ANDROID_CLI_BIN" \
  "https://dl.google.com/android/cli/${ANDROID_CLI_VERSION}/linux_x86_64/android-cli"
echo "$ANDROID_CLI_SHA256  $ANDROID_CLI_BIN" | sha256sum --check --strict -
chmod 755 "$ANDROID_CLI_BIN"
ln -s "$ANDROID_CLI_BIN" /usr/local/bin/android
printf '%s\n' --no-metrics > /root/.androidrc
install -m 644 -o vscode -g vscode /root/.androidrc /home/vscode/.androidrc
android sdk install platform-tools "platforms/android-$ANDROID_SDK_PLATFORM" "build-tools/$ANDROID_SDK_BUILD_TOOLS" \
  "build-tools/$ANDROID_GRADLE_BUILD_TOOLS" "ndk/$ANDROID_NDK_VERSION"
for package in platform-tools "platforms/android-$ANDROID_SDK_PLATFORM" "build-tools/$ANDROID_SDK_BUILD_TOOLS" \
  "build-tools/$ANDROID_GRADLE_BUILD_TOOLS" "ndk/$ANDROID_NDK_VERSION"; do
  test -f "$ANDROID_HOME/$package/package.xml" || { echo "the Android CLI did not install $package" >&2; exit 1; }
done
if [ -e /root/.android/cli/analytics ]; then
  echo "the Android CLI collected usage data despite --no-metrics in /root/.androidrc" >&2
  exit 1
fi
rm -rf /root/.android/cli
groupadd --system androidsdk
usermod --append --groups androidsdk vscode
chgrp -R androidsdk "$ANDROID_HOME"
chmod -R a+rX,g+w "$ANDROID_HOME"
find "$ANDROID_HOME" -type d -exec chmod g+s {} +
for tool in \
  "ndk/$ANDROID_NDK_VERSION/toolchains/llvm/prebuilt/linux-x86_64/bin/clang" \
  "ndk/$ANDROID_NDK_VERSION/toolchains/llvm/prebuilt/linux-x86_64/bin/x86_64-linux-android26-clang" \
  "build-tools/$ANDROID_SDK_BUILD_TOOLS/aapt2" \
  "build-tools/$ANDROID_SDK_BUILD_TOOLS/apksigner" \
  "build-tools/$ANDROID_GRADLE_BUILD_TOOLS/aapt2" \
  "platform-tools/adb"; do
  runuser -u vscode -- test -x "$ANDROID_HOME/$tool" || { echo "vscode cannot run $ANDROID_HOME/$tool" >&2; exit 1; }
done
runuser -u vscode -- test -x "$ANDROID_CLI_BIN" || { echo "vscode cannot run $ANDROID_CLI_BIN" >&2; exit 1; }
# A real write: test -w of Ubuntu's coreutils (uutils) reads the primary group of a user alone.
runuser -u vscode -- touch "$ANDROID_HOME/platforms/.writable" || { echo "vscode cannot install into $ANDROID_HOME" >&2; exit 1; }
rm "$ANDROID_HOME/platforms/.writable"
EOF

# Go, of the image above.
COPY --from=go /usr/local/go /usr/local/go

# The mygo CLI that builds the phone app, from the release that mygo/phone/versions.env
# pins, built with the Go above and installed in /usr/local/bin. Its module cache and
# its build cache are removed with the layer.
RUN --mount=type=bind,source=mygo/phone/versions.env,target=/tmp/phone.env <<EOF
set -eu
. /tmp/phone.env
test -n "$MYGO_VERSION"
export PATH=/usr/local/go/bin:$PATH
GOBIN=/usr/local/bin GOPATH=/tmp/gopath GOCACHE=/tmp/gocache GOTOOLCHAIN=local \
  go install "github.com/egoist/mygo/cmd/mygo@v$MYGO_VERSION"
rm -rf /tmp/gopath /tmp/gocache
mygo version | grep -F "$MYGO_VERSION"
EOF

# golangci-lint, of the image above.
COPY --from=golangci-lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint

# vfox, of the stage above: the one that the end-to-end tests against the real vfox
# run (VFOX_PLUS_E2E_VFOX), where it has no ~/.vfox of yours to touch. The archive
# holds it in a directory of the name of its version.
RUN --mount=type=bind,from=vfox,target=/tmp/vfox <<EOF
set -eu
mkdir /tmp/vfox-release
tar -xzf /tmp/vfox/vfox.tar.gz -C /tmp/vfox-release
install -m 755 /tmp/vfox-release/vfox_*_linux_x86_64/vfox /usr/local/bin/vfox
rm -rf /tmp/vfox-release
EOF

# GOTOOLCHAIN=local: never download another Go than the pinned one, as in the
# sandbox. The module cache and the build cache of Go share one volume.
ENV LANG=C.UTF-8 \
    GOPATH=/home/vscode/go \
    GOCACHE=/home/vscode/go/build-cache \
    GOTOOLCHAIN=local \
    GRADLE_USER_HOME=/home/vscode/.gradle \
    VFOX_PLUS_E2E_VFOX=/usr/local/bin/vfox \
    PATH=/usr/local/go/bin:/home/vscode/go/bin:/opt/android-sdk/cmdline-tools/latest/bin:/opt/android-sdk/platform-tools:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

USER vscode
WORKDIR /home/vscode
