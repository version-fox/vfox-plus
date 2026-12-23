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

# Drive the flows of the phone app that nothing but a device runs, on the emulator that runs, as the
# flows step of .github/workflows/phone.yml does (vfxtool measure-apk):
#
#   - the pairing by the camera (--check-live-scan): the back camera of the emulator shows the pairing
#     code that the computer makes, and the app has to read it as it comes into view, fill in the link
#     and ask to trust the computer, which the run then does;
#   - the plan of the phone (--check-plan): a plugin is picked in the registry, previewed, applied, and
#     undone once its tasks are done;
#   - the command palette (--check-palette): Ctrl+K opens it, "install java 21" has to offer "Install
#     java@21 by name", and in the screens in Chinese, "plan" has to offer "预演安装计划".
#
#   phone-flows.sh CAMERA_IMAGE
#
# CAMERA_IMAGE is the file that the emulator reads as its back camera: it was started with -camera-back
# imagefile:CAMERA_IMAGE, with a picture in the file (the step of the workflow makes a white one), which
# the run replaces with the code that the computer makes, each time that it opens the camera. The emulator
# is another one than the memory run's, and so is the computer (phone-desktop.sh profiles flows): the
# memory of the app is measured as before, on an emulator that has no camera. What this run measures is
# not read by anything; it goes to $RUNNER_TEMP/phone-e2e/flows/memory.
#
# It reads $RUNNER_TEMP/vfxtool, $RUNNER_TEMP/vfox-plus-e2e and the APK at $APK, runs in the root of the
# repository, and keeps its files in $RUNNER_TEMP/phone-e2e/flows: the screens, the dumps, the screenshots
# and the log of the app in shots/, the log of the tool in measure-apk.log, and the log of the desktop
# application in desktop.log, which the evidence step of the workflow copies into phone-e2e-android.
#
# The tool says in its log when each check starts and when it passes, with the lines "live scan: START"
# and "live scan: PASS", "plan: START" and "plan: PASS", "palette: START" and "palette: PASS". This script
# prints those lines again at the end, makes each "warning:" line one of the annotations of the run (the
# palette says one where Ctrl+K did not open it, and the button of the header did), lists the checks in
# the summary of the run, and fails where a check never said that it passed, whatever the exit status of
# the tool was.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: $0 CAMERA_IMAGE" >&2
  exit 2
fi
camera=$1
if [ ! -s "$camera" ]; then
  echo "::error title=The picture of the camera is not there::$camera: the emulator reads its back camera from it, and the step before this one makes it."
  exit 1
fi

dir="$RUNNER_TEMP/phone-e2e/flows"
shots="$dir/shots"
log="$dir/measure-apk.log"

# An app that is installed already would not start unpaired. The run is on the emulator of its own, so this
# is the guard of a script that is run twice on one.
if adb shell pm list packages dev.vfox.vfoxplus | grep -q .; then
  adb uninstall dev.vfox.vfoxplus
fi
shared/scripts/phone-desktop.sh profiles flows
mkdir -p "$dir"
rm -rf "$shots"

# The cameras that the emulator has, to read first where the check of the camera fails: with one that is
# the picture, "Photo" opens a preview that shows it.
echo "::group::The cameras of the emulator"
adb shell pm list features | grep -i camera || true
adb shell dumpsys media.camera | head -n 40 || true
echo "::endgroup::"

# measure-apk pairs with the computer at once, and asks it for a pairing link, and for the code of one, each
# time that it needs one (--loopback-link-file), which goes to a file of its own: a secret, never printed.
# One cold start is enough: its memory is not what this run is for, and the checks are.
status=0
"$RUNNER_TEMP/vfxtool" measure-apk --apk "$APK" --output "$dir/memory" --cold-runs 1 --settle 10 \
  --loopback-link-file "$dir/loopback-link.txt" --link-host 10.0.2.2 --pair-link-file "$dir/pairing-link.txt" \
  --shots "$shots" --mobile-network --check-live-scan "$camera" --check-plan --check-palette 2>&1 | tee "$log" || status=$?

echo "::group::What the checks of the flows said"
grep -E '^(live scan|plan|palette): (START|PASS|warning)' "$log" || true
echo "::endgroup::"

# The line of a warning is an annotation, so that a run that went on after one says so where it is read first.
grep -E '^(live scan|plan|palette): warning' "$log" | while IFS= read -r line; do
  echo "::warning title=A check of the flows went on after a warning::$line"
done || true

# A check that the log does not say passed did not run to its end, even where the tool ended well. One that
# never started (no "START" line) was not reached, because the check before it failed, which the tool says
# itself: it is a failure of its own only where the tool ended well, as a check that was skipped.
tool_status=$status
{
  echo "### The flows of the phone app on an emulator with a camera"
  echo
  echo "| Check | Flag | Result |"
  echo "| --- | --- | --- |"
} >"$dir/summary.md"
for check in "live scan" plan palette; do
  case "$check" in
    "live scan") what="pairing by the camera" flag="--check-live-scan" ;;
    plan) what="plan: pick, preview, apply, undo" flag="--check-plan" ;;
    palette) what="command palette: Ctrl+K, search in English and in Chinese" flag="--check-palette" ;;
  esac
  if grep -q "^$check: PASS" "$log"; then
    echo "| $what | \`$flag\` | passed |" >>"$dir/summary.md"
  elif grep -q "^$check: START" "$log"; then
    echo "| $what | \`$flag\` | **did not pass** |" >>"$dir/summary.md"
    echo "::error title=The $check check did not pass::The log of the run has \"$check: START\" and no \"$check: PASS\"; see measure-apk.log and shots-of-the-flows in the phone-e2e-android artifact."
    status=1
  else
    echo "| $what | \`$flag\` | **did not run** |" >>"$dir/summary.md"
    if [ "$tool_status" -eq 0 ]; then
      echo "::error title=The $check check did not run::The tool ended well and its log has no line \"$check: START\"; see measure-apk.log."
      status=1
    fi
  fi
done
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  cat "$dir/summary.md" >>"$GITHUB_STEP_SUMMARY"
fi

# Where the emulator broke under the run, as the one of the memory run sometimes does, the failure says nothing
# of the app: say so, so that the run is read as one to start again.
if [ "$status" -ne 0 ]; then
  if why="$(shared/scripts/phone-broken.sh "$shots" 2>/dev/null)"; then
    echo "::warning title=The emulator broke under the flows::$why: that says nothing of the app, run the job again."
  fi
fi
exit "$status"
