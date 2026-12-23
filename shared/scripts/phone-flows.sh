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
#   - the pairing by the camera (--check-live-scan): the back camera of the emulator shows a picture that
#     the tool puts in its file, and the app has to read the pairing code that the computer makes as it
#     comes into view, fill in the link and ask to trust the computer, which the run then does. The
#     preview shows only a part of the picture, zoomed in, and which part depends on the emulator, so the
#     tool has the camera show a gradient first, measures from a screenshot which part of it the preview
#     shows, and draws the code whole in that part (the line "calibration:" says what it measured);
#   - the plan of the phone (--check-plan): a plugin is picked in the registry, previewed, applied, and
#     undone once its tasks are done;
#   - the command palette (--check-palette): Ctrl+K opens it, "install java 21" has to offer "Install
#     java@21 by name", and in the screens in Chinese, "plan" has to offer "预演安装计划".
#
#   phone-flows.sh CAMERA_IMAGE
#
# CAMERA_IMAGE is the file that the emulator reads as its back camera: it was started with -camera-back
# imagefile:CAMERA_IMAGE, with a picture in the file (the step of the workflow makes a white one), which
# the run replaces with the picture that it wants the camera to show (the gradient, then the code), each
# time that it opens the camera. The emulator is another one than the memory run's, and so is the computer
# (phone-desktop.sh profiles flows): the memory of the app is measured as before, on an emulator that has
# no camera. What this run measures is not read by anything; it goes to $RUNNER_TEMP/phone-e2e/flows/memory.
#
# It reads $RUNNER_TEMP/vfxtool, $RUNNER_TEMP/vfox-plus-e2e and the APK at $APK, runs in the root of the
# repository, and keeps its files in $RUNNER_TEMP/phone-e2e/flows: the screens, the dumps, the screenshots
# and the log of the app in shots/, the log of the tool in measure-apk.log, and the log of the desktop
# application in desktop.log, which the evidence step of the workflow copies into phone-e2e-android.
#
# The three checks are each their own. The tool says in its log when each starts and how it ends, with the
# lines "live scan: START" and "live scan: PASS" or "live scan: FAIL: why", and the same for "plan:" and
# "palette:". A check that fails does not keep the ones after it from running: where the camera pairs
# nothing in three tries, the phone is paired with the link, so that the plan and the palette run, and the
# tool ends with all of what failed. This script prints the lines of the three checks again at the end,
# makes each "warning:" line one of the annotations of the run (the palette says one where Ctrl+K did not
# open it, and the button of the header did; the camera says one where the window of the preview was not
# measured, or the code is not where it was drawn), lists the checks in the summary of the run with the
# reason of each that failed and what the calibration measured, and fails where a check never said that it
# passed, whatever the exit status of the tool was.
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

# Every line of the three checks: the calibration of the camera (what the preview shows, and where), each try,
# the black of the code on the screen, and how each check ended are what is read first where one fails.
echo "::group::What the checks of the flows said"
grep -E '^(live scan|plan|palette): ' "$log" || true
echo "::endgroup::"

# The line of a warning is an annotation, so that a run that went on after one says so where it is read first. A warning
# is "check: warning: ...", or of the camera "live scan: try 2 of 3: warning: ..." and "live scan: live-scan-2: warning: ...".
grep -E '^(live scan|plan|palette): ([^:]*: )?warning: ' "$log" | while IFS= read -r line; do
  echo "::warning title=A check of the flows went on after a warning::${line//%/%25}"
done || true

# A check that the log does not say passed did not run to its end, even where the tool ended well. One that
# never started (no "START" line) was not reached: the tool failed before it (the install, the pairing, a tab,
# the memory, which its own error says), and that is a failure of this script's only where the tool ended well,
# as a check that was skipped. The checks are independent, so a check that failed does not make the ones after
# it "did not run": they say what they did.
tool_status=$status
{
  echo "### The flows of the phone app on an emulator with a camera"
  echo
  echo "| Check | Flag | Result |"
  echo "| --- | --- | --- |"
} >"$dir/summary.md"
reasons=""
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
    # What the tool said of why: its "FAIL" line, cut to what fits an annotation, with what would break the table or
    # the code span of the summary changed.
    reason="$(grep -m1 "^$check: FAIL: " "$log" | cut -c1-600 | tr '`|' "'/" || true)"
    if [ -z "$reason" ]; then
      reason="the log has no FAIL line: the run ended in the middle of the check"
    fi
    reasons+="- **$what**: \`$reason\`"$'\n'
    echo "::error title=The $check check did not pass::${reason//%/%25}. See measure-apk.log and shots-of-the-flows in the phone-e2e-android artifact."
    status=1
  else
    echo "| $what | \`$flag\` | **did not run** |" >>"$dir/summary.md"
    if [ "$tool_status" -eq 0 ]; then
      echo "::error title=The $check check did not run::The tool ended well and its log has no line \"$check: START\"; see measure-apk.log."
      status=1
    fi
  fi
done
{
  if [ -n "$reasons" ]; then
    echo
    printf '%s' "$reasons"
  fi
  # What the tool ended with, which says why a check did not run: its error is the line that begins with its name,
  # and the lines after it, where several checks failed.
  if [ "$tool_status" -ne 0 ]; then
    tool_error="$(sed -n '/^vfxtool measure-apk: /,$p' "$log" | cut -c1-700 | head -n 12 | tr '`' "'" || true)"
    if [ -n "$tool_error" ]; then
      echo
      echo "What the tool ended with:"
      echo
      echo '```text'
      echo "$tool_error"
      echo '```'
    fi
  fi
  # What the camera was measured to show, and what it did with each try, which says at a glance whether the
  # window of the preview was found and where the code was drawn in it.
  camera_lines="$(grep -E '^live scan: ' "$log" | cut -c1-700 | head -n 40 | tr '`' "'" || true)"
  if [ -n "$camera_lines" ]; then
    echo
    echo "What the camera showed, as the tool measured it:"
    echo
    echo '```text'
    echo "$camera_lines"
    echo '```'
  fi
} >>"$dir/summary.md"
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
