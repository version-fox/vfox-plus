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

# Stop an emulator that a session before left running, so that the session that comes starts one of its own.
# .github/workflows/phone.yml runs this before each session of the emulator but the first: the emulator runner stops its
# emulator from inside its own process, which a step that its timeout stops does not reach (the action has no step that runs
# after it), and the next session, on the same port and the same AVD, would find the old emulator booted and run its script on
# it, or wait on one that answers no longer.
#
# Usage: ANDROID_HOME=SDK shared/scripts/phone-emulator-stop.sh
# EMULATOR_STOP_WAIT is how many seconds each of the two ways is waited for (30), which the test of the script shortens.

set -euo pipefail

adb="${ANDROID_HOME:?the Android SDK}/platform-tools/adb"
wait="${EMULATOR_STOP_WAIT:-30}"

# listed says whether adb lists an emulator on the port that the runner starts its emulator on.
listed() {
  case "$(timeout 20 "$adb" devices 2>/dev/null || true)" in
  *emulator-5554*) return 0 ;;
  *) return 1 ;;
  esac
}

# gone waits up to $wait seconds for adb to list it no longer.
gone() {
  local until=$((SECONDS + wait))
  while listed; do
    if [ "$SECONDS" -ge "$until" ]; then return 1; fi
    sleep 1
  done
}

if ! listed; then
  exit 0
fi
echo "::warning::the emulator of a session before is still running: stopping it"
timeout 10 "$adb" -s emulator-5554 emu kill || true
if gone; then
  exit 0
fi
# One that does not answer is ended by its process.
pkill -KILL -f qemu-system || true
if gone; then
  exit 0
fi
echo "::error::the emulator of a session before is still listed"
exit 1
