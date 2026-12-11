#!/usr/bin/env bash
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

# Build the phone app with mygo for the workflows that do (phone.yml, devcontainer.yml
# and release.yml).
#
# Maven Central answers "Too Many Requests" (429) to the runners of GitHub, on purpose, for
# the traffic that they make: it failed the dev container job on 2026-12-06, and the rehearsal
# of a release three times in a row on 2026-12-07. So the workflows name a mirror of it in
# VFOX_PLUS_MAVEN_MIRROR, and the build reads Maven Central there: Gradle reads the init
# scripts of the init.d of its user home (GRADLE_USER_HOME, else ~/.gradle), and this script
# puts maven-central-mirror.gradle there for the build and takes it away after it. Without the
# variable it puts nothing there, and leaves the Gradle user home as it is.
#
# It builds up to three times when what Gradle downloads is refused or cut, from the mirror,
# from Google's Maven repository or from the Gradle Plugin Portal. Any other failure ends the
# script at once, with the output of the build.
#
# Where the workflow names the NDK of mygo/phone/versions.env (ANDROID_NDK_VERSION), the build
# takes that one, and not the one that the runners of GitHub name in ANDROID_NDK_HOME.
#
#   android-build.sh MYGO_BUILD_ARGUMENT...
#
# It runs `mygo build` with the arguments, in the directory it is run in, which is the one
# of the phone app (mygo/phone).
set -uo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: $0 MYGO_BUILD_ARGUMENT..." >&2
  exit 2
fi

# mygo compiles the Go code of the app with the clang of the NDK that ANDROID_NDK_HOME names,
# else with the newest NDK of the SDK. The runners of GitHub set ANDROID_NDK_HOME to an NDK of
# their own: the APK of phone.yml on 2026-12-07 was built with their r27d, while the workflow
# had installed the r28c of mygo/phone/versions.env. So where the workflow names the pinned NDK
# (ANDROID_NDK_VERSION, which phone.yml and release.yml read from that file), the build takes
# it from the SDK, and the script ends when the SDK does not hold it. Without the variable, as
# in the dev container, whose SDK holds the pinned NDK alone, ANDROID_NDK_HOME stays as it is.
if [ -n "${ANDROID_NDK_VERSION:-}" ]; then
  ndk="${ANDROID_HOME:-}/ndk/$ANDROID_NDK_VERSION"
  if [ -z "${ANDROID_HOME:-}" ] || [ ! -d "$ndk" ]; then
    echo "::error::The NDK $ANDROID_NDK_VERSION of mygo/phone/versions.env is not in the Android SDK (ANDROID_HOME=${ANDROID_HOME:-}): install ndk;$ANDROID_NDK_VERSION."
    exit 1
  fi
  export ANDROID_NDK_HOME="$ndk"
  echo "mygo compiles the Go code of the app with the NDK $ANDROID_NDK_VERSION ($ndk)."
fi

# What Gradle says when a download is cut or refused, and not when the build is wrong.
refused='status code (429|5[0-9][0-9])|Premature EOF|Unexpected end of file from server|Connection reset|(Read|Connect|connect) timed out|Remote host terminated the handshake'

output=$(mktemp)
# The init script of the mirror, and the directory of init scripts when this script made it.
mirror_script=
made_init_d=
cleanup() {
  rm -f "$output"
  if [ -n "$mirror_script" ]; then
    rm -f "$mirror_script"
  fi
  if [ -n "$made_init_d" ]; then
    rmdir "$made_init_d" 2>/dev/null || true
  fi
}
trap cleanup EXIT

if [ -n "${VFOX_PLUS_MAVEN_MIRROR:-}" ]; then
  init_d="${GRADLE_USER_HOME:-$HOME/.gradle}/init.d"
  if [ ! -d "$init_d" ]; then
    made_init_d=$init_d
  fi
  mirror_script="$init_d/vfox-plus-maven-central-mirror.gradle"
  if ! mkdir -p "$init_d" || ! cp "$(dirname "$0")/maven-central-mirror.gradle" "$mirror_script"; then
    echo "::error::The init script of the mirror of Maven Central could not be put into $init_d."
    exit 1
  fi
  echo "Gradle reads Maven Central at $VFOX_PLUS_MAVEN_MIRROR ($mirror_script)."
fi

tries=3
for try in $(seq "$tries"); do
  if mygo build "$@" 2>&1 | tee "$output"; then
    exit 0
  fi
  if [ "$try" -eq "$tries" ] || ! grep -Eq "$refused" "$output"; then
    break
  fi
  wait=$((try * 60))
  echo "::warning title=The phone app is built again::A download of the build was refused (try $try of $tries), so the build waits ${wait} s."
  sleep "$wait"
done
echo "::error::mygo build failed."
exit 1
