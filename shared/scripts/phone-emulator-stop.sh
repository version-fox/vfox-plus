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
# EMULATOR_STOP_GRACE is how many seconds an emulator that is on its way out is given to be gone before it counts as left
# running (10), and EMULATOR_STOP_WAIT how many each of the two ways to stop it is waited for (30); the test of the script
# shortens both.

set -euo pipefail

adb="${ANDROID_HOME:?the Android SDK}/platform-tools/adb"
grace="${EMULATOR_STOP_GRACE:-10}"
wait="${EMULATOR_STOP_WAIT:-30}"

# listed says whether there is an emulator to stop: adb lists one on the port that the runner starts its emulator on, or, where
# adb does not answer, which says nothing of what runs, the process of an emulator is there.
listed() {
  local devices
  if devices="$(timeout 20 "$adb" devices 2>/dev/null)"; then
    case "$devices" in
    *emulator-5554*) return 0 ;;
    *) return 1 ;;
    esac
  fi
  pgrep -f qemu-system >/dev/null
}

# gone waits up to $1 seconds for there to be none.
gone() {
  local until=$((SECONDS + $1))
  while listed; do
    if [ "$SECONDS" -ge "$until" ]; then return 1; fi
    sleep 1
  done
}

# The runner ends its emulator with `emu kill`, which does not wait for it to be gone: one that goes on its own in a moment was
# not left running.
if gone "$grace"; then
  exit 0
fi
echo "::warning::the emulator of a session before is still running: stopping it"
timeout 10 "$adb" -s emulator-5554 emu kill || true
if gone "$wait"; then
  exit 0
fi
# One that does not answer is ended by its process.
pkill -KILL -f qemu-system || true
if gone "$wait"; then
  exit 0
fi
echo "::error::the emulator of a session before is still running"
exit 1
