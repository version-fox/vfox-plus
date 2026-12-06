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
# and release.yml), up to three times when what Gradle downloads is refused: Maven Central
# answers "Too Many Requests" (429) to the runners of GitHub when many of them ask at once,
# which failed the dev container job on 2026-12-06. Any other failure ends the script at
# once, with the output of the build.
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

# What Gradle says when a download is cut or refused, and not when the build is wrong.
refused='status code (429|5[0-9][0-9])|Premature EOF|Unexpected end of file from server|Connection reset|(Read|Connect|connect) timed out|Remote host terminated the handshake'

tries=3
output=$(mktemp)
trap 'rm -f "$output"' EXIT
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
