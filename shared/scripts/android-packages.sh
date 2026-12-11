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

# Install packages of the Android SDK in the jobs of .github/workflows with the
# Android CLI, which Google ships in the place of the deprecated sdkmanager, up to
# three times: Google has cut downloads of the emulator and of its system image
# ("Premature EOF"), which failed the job.
#
#   android-packages.sh PACKAGE...
#
# A PACKAGE is a path of the Android CLI, such as platforms/android-36. The CLI of
# ANDROID_CLI_VERSION, checked against ANDROID_CLI_SHA256 (both of
# mygo/phone/versions.env, which the jobs put in their environment), is downloaded
# to RUNNER_TEMP and installs into ANDROID_HOME, that of
# android-actions/setup-android. It runs with --no-metrics, so that it sends no
# usage data to Google. It ends with 0 for a package that it does not have, so
# each package is looked for once it ran.
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: $0 PACKAGE..." >&2
  exit 2
fi
: "${ANDROID_HOME:?}" "${ANDROID_CLI_VERSION:?}" "${ANDROID_CLI_SHA256:?}"

cli="${RUNNER_TEMP:-${TMPDIR:-/tmp}}/android-cli"
if ! echo "$ANDROID_CLI_SHA256  $cli" | sha256sum --check --status >/dev/null 2>&1; then
  curl -fsSL --retry 5 --retry-all-errors -o "$cli" \
    "https://dl.google.com/android/cli/$ANDROID_CLI_VERSION/linux_x86_64/android-cli"
  echo "$ANDROID_CLI_SHA256  $cli" | sha256sum --check --strict -
fi
chmod 755 "$cli"

tries=3
for try in $(seq "$tries"); do
  if "$cli" --no-metrics sdk install "$@"; then
    missing=()
    for package in "$@"; do
      [ -f "$ANDROID_HOME/${package%@*}/package.xml" ] || missing+=("$package")
    done
    if [ "${#missing[@]}" -eq 0 ]; then
      exit 0
    fi
    echo "The Android CLI did not install: ${missing[*]}"
  fi
  if [ "$try" -lt "$tries" ]; then
    echo "::warning title=The Android SDK is installed again::the Android CLI failed (try $try of $tries)."
    sleep 20
  fi
done
echo "::error::the Android CLI failed in $tries tries."
exit 1
