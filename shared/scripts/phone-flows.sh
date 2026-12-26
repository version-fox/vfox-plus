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

# Drive the flows of the phone app that nothing but a device runs, in two sessions, each on an emulator of its
# own, as the steps of .github/workflows/phone.yml do (vfxtool measure-apk):
#
#   phone-flows.sh scan CAMERA_IMAGE [--report-broken | --again]
#   phone-flows.sh plan [--report-broken | --again]
#   phone-flows.sh summary
#
#   - scan, on an emulator whose back camera shows a picture: the pairing by the camera (--check-live-scan):
#     the app has to read the pairing code that the computer makes as it comes into view, fill in the link and
#     ask to trust the computer, which the run then does. The preview shows only a part of the picture, zoomed
#     in, and which part depends on the emulator, so the tool has the camera show a gradient first, measures
#     from a screenshot which part of it the preview shows, and draws the code whole in that part (the line
#     "calibration:" says what it measured);
#   - plan, on an emulator that has no camera, which draws with lavapipe as the one of the pictures does: the
#     plan of the phone (--check-plan), in which a plugin is picked in the registry, previewed, applied, and
#     undone once its tasks are done, and the command palette (--check-palette), which Ctrl+K opens, where
#     "install java 21" has to offer "Install java@21 by name", and in the screens in Chinese, "plan" has to
#     offer "预演安装计划". The phone is paired through the deep link, as the memory run does it: the camera is
#     not what these two checks are for. The fake vfox of its computer remembers what the plan adds
#     (phone-desktop.sh --remember): without it the list is the same after the plan as before, and the undo, which
#     takes back what the plan added to the list, has nothing to take back;
#   - summary, on no emulator: the three checks of the two sessions, each with the session and the attempt that
#     it passed in, as one table for the summary of the run.
#
# CAMERA_IMAGE is the file that the emulator reads as its back camera: it was started with -camera-back
# imagefile:CAMERA_IMAGE, with a picture in the file (the step of the workflow makes a white one), which the run
# replaces with the picture that it wants the camera to show (the gradient, then the code), each time that it
# opens the camera. The emulators are other ones than the memory run's, and so are the computers
# (phone-desktop.sh profiles flows-scan, flows-plan): the memory of the app is measured as before, on an emulator
# that has no camera. What these runs measure of the memory is not read by anything.
#
# Where the emulator of a session breaks under it, as an emulator of CI sometimes does (the process of QEMU ends
# with a signal while it draws; the tool says "the emulator no longer answers" within seconds, and
# phone-broken.sh says why), the failure says nothing of the app, and the session has to run again on a new
# emulator. With --report-broken, a run that fails on an emulator that broke ends well, says measure-again=true
# in the outputs of its step, and leaves what it found in broke.txt, for a step that runs it again with --again
# (once: --again never reports a break, and fails with it). The second attempt keeps its files beside the first
# one's, under the name of the session with -again, and neither takes the other's place: the first one's are the
# evidence of the break.
#
# It reads $RUNNER_TEMP/vfxtool, $RUNNER_TEMP/vfox-plus-e2e and the APK at $APK, runs in the root of the
# repository, and keeps its files of each attempt in $RUNNER_TEMP/phone-e2e/flows-SESSION (flows-SESSION-again
# for the second attempt): the screens, the dumps, the screenshots and the log of the app in shots/, the log of
# the tool in measure-apk.log, the log of the desktop application in desktop.log, how each check ended in
# results.tsv (the check, passed, failed, broke or not run, and why, separated by tabs), how long the tool ran in
# seconds.txt, and why the emulator broke, if it did, in broke.txt. The evidence step of the workflow copies them
# into phone-e2e-android.
#
# The checks are each their own. The tool says in its log when each starts and how it ends, with the lines
# "live scan: START" and "live scan: PASS" or "live scan: FAIL: why", and the same for "plan:" and "palette:".
# A check that fails does not keep the ones after it from running: where the camera pairs nothing in three
# tries, the phone is paired with the link, and the tool ends with all of what failed. This script prints the
# lines of the checks again at the end, makes each "warning:" line one of the annotations of the run (the palette
# says one where Ctrl+K did not open it, and the button of the header did; the camera says one where the window
# of the preview was not measured, or the code is not where it was drawn), and fails where a check never said
# that it passed, whatever the exit status of the tool was. The summary of the run is the work of `summary`,
# which reads what the attempts left, takes the second attempt of a session where there is one, and fails where a
# check of it did not pass.
set -euo pipefail

usage() {
  echo "usage: $0 scan CAMERA_IMAGE [--report-broken | --again]" >&2
  echo "       $0 plan [--report-broken | --again]" >&2
  echo "       $0 summary" >&2
  exit 2
}

root="$RUNNER_TEMP/phone-e2e"
# The three backticks that fence a block of code in the summary, which a format of printf in single quotes cannot hold.
fence=$'\x60\x60\x60'

# What each check is and which flag of the tool runs it, set in what and flag.
what="" flag=""
describe() {
  case "$1" in
    "live scan") what="pairing by the camera" flag="--check-live-scan" ;;
    plan) what="plan: pick, preview, apply, undo" flag="--check-plan" ;;
    palette) what="command palette: Ctrl+K, search in English and in Chinese" flag="--check-palette" ;;
  esac
}

# The checks of a session, in the array checks, and what the tool is asked for them, in the array flags.
checks=() flags=()
set_checks() {
  case "$1" in
    scan) checks=("live scan") flags=(--check-live-scan "${camera:-}") ;;
    plan) checks=(plan palette) flags=(--check-plan --check-palette) ;;
  esac
}

# A time in seconds as minutes and seconds.
minutes() {
  printf '%dm%02ds' $(($1 / 60)) $(($1 % 60))
}

# Make what a log said fit a table, a code span or an annotation: no tab, no pipe, no backtick, and no more than
# a number of characters.
tidy() {
  cut -c1-"${1:-600}" | tr '\t`|' " '/"
}

# The summary of the run: the three checks as the sessions that ran them left them, for $GITHUB_STEP_SUMMARY.
summary() {
  local out="$root/flows-summary.md" failed=0 notes="" reasons="" ended="" camera_lines=""
  local session first again final attempt state reason result check broke line seconds block tool_error
  # Where neither session ran there is no directory of the sessions, and the table that says so is what this step is for: without the
  # directory the redirects below fail, and the table is lost to their errors.
  mkdir -p "$root" || return
  {
    echo "### The flows of the phone app on emulators"
    echo
    echo "| Check | Flag | Session | Attempt | Time of the script | Result |"
    echo "| --- | --- | --- | --- | --- | --- |"
  } >"$out"
  for session in scan plan; do
    set_checks "$session"
    first="$root/flows-$session"
    again="$root/flows-$session-again"
    final="" attempt="did not run"
    if [ -s "$again/results.tsv" ]; then
      final=$again attempt="2nd, on a new emulator"
    elif [ -s "$first/results.tsv" ]; then
      final=$first attempt="1st"
    fi
    # What the emulator of the first attempt broke under, which the second attempt took the place of in the table. A second attempt that
    # left no results may not have been run, or may have been stopped before the script wrote them (the timeout of its step ends the
    # script where it is), and the files do not tell the two apart: the note says what is true of both.
    if [ -s "$first/broke.txt" ]; then
      broke="$(head -n 1 "$first/broke.txt" | tidy 400)"
      if [ "$final" = "$again" ]; then
        notes+="- The emulator of the first attempt of the **$session** session broke (\`$broke\`): the session ran again on a new emulator, and the table has what the second attempt did."$'\n'
      else
        notes+="- The emulator of the first attempt of the **$session** session broke (\`$broke\`), and the second attempt left no results: it was not run, or its step ended before the script did."$'\n'
      fi
    fi
    if [ -s "$again/broke.txt" ]; then
      broke="$(head -n 1 "$again/broke.txt" | tidy 400)"
      notes+="- The emulator of the second attempt of the **$session** session broke too (\`$broke\`)."$'\n'
    fi
    seconds="-"
    if [ -n "$final" ] && [ -s "$final/seconds.txt" ]; then
      seconds="$(minutes "$(head -n 1 "$final/seconds.txt")")"
    fi
    for check in "${checks[@]}"; do
      describe "$check"
      state="not run" reason="the session left no results: its step did not run, or ended before the script did"
      if [ -n "$final" ]; then
        # The line of the check in the results of the attempt: the check, its state and the reason, separated by tabs.
        line="$(awk -F '\t' -v check="$check" '$1 == check { print; exit }' "$final/results.tsv")"
        if [ -n "$line" ]; then
          state="$(printf '%s' "$line" | cut -f2)"
          reason="$(printf '%s' "$line" | cut -f3)"
        fi
      fi
      case "$state" in
        passed) result="passed" ;;
        broke) result="**did not pass**: the emulator broke" failed=1 ;;
        failed) result="**did not pass**" failed=1 ;;
        *) result="**did not run**" failed=1 ;;
      esac
      echo "| $what | \`$flag\` | $session | $attempt | $seconds | $result |" >>"$out"
      if [ "$state" != passed ]; then
        reasons+="- **$what**: \`${reason:-no reason was kept}\`"$'\n'
      fi
    done
    if [ -n "$final" ]; then
      if [ "$session" = scan ]; then
        # What the camera was measured to show, and what it did with each try, which says at a glance whether the window
        # of the preview was found and where the code was drawn in it.
        camera_lines="$(grep -E '^live scan: ' "$final/measure-apk.log" 2>/dev/null | cut -c1-700 | head -n 40 | tr '`' "'" || true)"
      fi
      if awk -F '\t' '$2 != "passed" { found = 1 } END { exit !found }' "$final/results.tsv"; then
        # What the tool ended with, which says why a check did not run: its error is the line that begins with its name,
        # and the lines after it, where several checks failed.
        tool_error="$(sed -n '/^vfxtool measure-apk: /,$p' "$final/measure-apk.log" 2>/dev/null | cut -c1-700 | head -n 12 | tr '`' "'" || true)"
        if [ -n "$tool_error" ]; then
          printf -v block 'What the tool of the %s session ended with:\n\n%stext\n%s\n%s\n' "$session" "$fence" "$tool_error" "$fence"
          ended+=$'\n'"$block"
        fi
      fi
    fi
  done
  {
    if [ -n "$notes" ]; then
      echo
      printf '%s' "$notes"
    fi
    if [ -n "$reasons" ]; then
      echo
      echo "What did not pass:"
      echo
      printf '%s' "$reasons"
    fi
    if [ -n "$ended" ]; then
      printf '%s' "$ended"
    fi
    if [ -n "$camera_lines" ]; then
      echo
      echo "What the camera showed, as the tool measured it:"
      echo
      echo '```text'
      echo "$camera_lines"
      echo '```'
    fi
  } >>"$out"
  cat "$out"
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    cat "$out" >>"$GITHUB_STEP_SUMMARY"
  fi
  if [ "$failed" -ne 0 ]; then
    echo "::error title=The flows of the phone app did not all pass::A check of the sessions \"scan\" and \"plan\" did not pass, or did not run: see the summary of the run, and shots-of-the-flows-* and the *-measure-apk.log files in the phone-e2e-android artifact."
    return 1
  fi
}

if [ "$#" -lt 1 ]; then
  usage
fi
mode=$1
shift
camera=""
case "$mode" in
  summary)
    [ "$#" -eq 0 ] || usage
    if summary; then
      exit 0
    fi
    exit 1
    ;;
  scan)
    [ "$#" -ge 1 ] || usage
    camera=$1
    shift
    ;;
  plan) ;;
  *) usage ;;
esac
attempt=first report_broken=0
for argument in "$@"; do
  case "$argument" in
    --report-broken) report_broken=1 ;;
    --again) attempt=again ;;
    *) usage ;;
  esac
done
if [ "$report_broken" -eq 1 ] && [ "$attempt" = again ]; then
  usage
fi
if [ "$mode" = scan ] && [ ! -s "$camera" ]; then
  echo "::error title=The picture of the camera is not there::$camera: the emulator reads its back camera from it, and the step before this one makes it."
  exit 1
fi
set_checks "$mode"

# The name of the computer, of the directory and of the evidence of the attempt.
name="flows-$mode"
if [ "$attempt" = again ]; then
  name="$name-again"
fi
dir="$root/$name"
shots="$dir/shots"
log="$dir/measure-apk.log"
# The time that the run began, which says of a core dump of QEMU whether it is this emulator's (phone-broken.sh).
since="$(date +%s)"
began=$SECONDS

mkdir -p "$dir"
rm -rf "$shots"
rm -f "$dir/results.tsv" "$dir/broke.txt" "$dir/seconds.txt"
: >"$log"

# What the session does on the emulator, as a function that ends with the first command that fails, so that a run
# that fails before the tool is told what it ended with below as well (a device that is gone fails the commands
# of the preparation too).
run_session() {
  # An app that is installed already would not start unpaired. The run is on the emulator of its own, so this
  # is the guard of a script that is run twice on one. The list is read before it is looked at: under pipefail,
  # `adb ... | grep -q .` is a race, as grep ends at the first line, and an adb that is still writing dies of SIGPIPE,
  # which fails the pipeline (ShellCheck SC2337).
  if [ -n "$(adb shell pm list packages dev.vfox.vfoxplus)" ]; then
    adb uninstall dev.vfox.vfoxplus || return
  fi
  # The plan session applies a plan and undoes it, and the undo takes back only what it sees the plan add in what vfox lists, so the
  # fake vfox of its computer remembers what it is asked to add (--remember). The scan session changes nothing that vfox lists.
  if [ "$mode" = plan ]; then
    # What the plan does is said as it ends, for eight seconds, and a read of the screen of an emulator takes seconds of them: the fake
    # vfox takes long enough over adding the plugin that the check is reading the screen by then.
    VFOX_PLUS_FAKE_ADD_DELAY=20 shared/scripts/phone-desktop.sh --remember profiles "$name" || return
  else
    shared/scripts/phone-desktop.sh profiles "$name" || return
  fi
  if [ "$mode" = scan ]; then
    # The cameras that the emulator has, to read first where the check of the camera fails: with one that is
    # the picture, "Photo" opens a preview that shows it.
    echo "::group::The cameras of the emulator"
    adb shell pm list features | grep -i camera || true
    adb shell dumpsys media.camera | head -n 40 || true
    echo "::endgroup::"
  fi
  # measure-apk pairs with the computer at once, and asks it for a pairing link, and for the code of one, each
  # time that it needs one (--loopback-link-file), which goes to a file of its own: a secret, never printed.
  # One cold start is enough: its memory is not what this run is for, and the checks are.
  "$RUNNER_TEMP/vfxtool" measure-apk --apk "$APK" --output "$dir/memory" --cold-runs 1 --settle 10 \
    --loopback-link-file "$dir/loopback-link.txt" --link-host 10.0.2.2 --pair-link-file "$dir/pairing-link.txt" \
    --shots "$shots" --mobile-network "${flags[@]}" 2>&1 | tee "$log"
}
status=0
run_session || status=$?
seconds=$((SECONDS - began))
echo "$seconds" >"$dir/seconds.txt"
echo "the $mode session ($attempt attempt) ran for $(minutes "$seconds") and the tool ended with status $status"

# Every line of the checks: the calibration of the camera (what the preview shows, and where), each try, the black
# of the code on the screen, and how each check ended are what is read first where one fails.
echo "::group::What the checks of the flows said"
grep -E '^(live scan|plan|palette): ' "$log" || true
echo "::endgroup::"

# The line of a warning is an annotation, so that a run that went on after one says so where it is read first. A warning
# is "check: warning: ...", or of the camera "live scan: try 2 of 3: warning: ..." and "live scan: live-scan-2: warning: ...".
grep -E '^(live scan|plan|palette): ([^:]*: )?warning: ' "$log" | while IFS= read -r line; do
  echo "::warning title=A check of the flows went on after a warning::${line//%/%25}"
done || true

# Where the emulator broke under the run, the failure says nothing of the app: the tool says so itself where its device
# is gone ("the emulator no longer answers"), and phone-broken.sh looks at the emulator, at its log, and at the core
# dumps of QEMU since the run began.
broke=""
if [ "$status" -ne 0 ]; then
  if why="$(shared/scripts/phone-broken.sh "$shots" "$since" 2>/dev/null)"; then
    broke=$why
  elif grep -q 'the emulator no longer answers' "$log"; then
    broke="$(grep -m1 'the emulator no longer answers' "$log" | cut -c1-300)"
  fi
  if [ -n "$broke" ]; then
    broke="$(printf '%s' "$broke" | tidy 400)"
    printf '%s\n' "$broke" >"$dir/broke.txt"
  fi
fi

# How each check ended. A check that the log does not say passed did not run to its end, even where the tool ended well.
# One that never started (no "START" line) was not reached: the tool failed before it (the install, the pairing, a tab,
# the memory, which its own error says). The checks are independent, so a check that failed does not make the ones
# after it "did not run": they say what they did. Where the emulator broke, the checks that did not pass are the ones
# that it broke under.
unfinished=0 annotated=0
for check in "${checks[@]}"; do
  describe "$check"
  if grep -q "^$check: PASS" "$log"; then
    state=passed reason=""
  elif [ -n "$broke" ]; then
    state=broke reason=$broke
  elif grep -q "^$check: START" "$log"; then
    state=failed
    # What the tool said of why: its "FAIL" line, cut to what fits an annotation.
    reason="$(grep -m1 "^$check: FAIL: " "$log" | tidy 600 || true)"
    if [ -z "$reason" ]; then
      reason="the log has no FAIL line: the run ended in the middle of the check"
    fi
  else
    state="not run"
    reason="the log has no line \"$check: START\": the tool ended before it, with status $status"
    if [ "$status" -eq 0 ]; then
      echo "::error title=The $check check did not run::The tool ended well and its log has no line \"$check: START\"; see $name-measure-apk.log."
    fi
  fi
  printf '%s\t%s\t%s\n' "$check" "$state" "$reason" >>"$dir/results.tsv"
  if [ "$state" != passed ]; then
    unfinished=1
  fi
  if [ "$state" = failed ]; then
    annotated=1
    echo "::error title=The $check check did not pass::${reason//%/%25}. See $name-measure-apk.log and shots-of-the-$name in the phone-e2e-android artifact."
  fi
done
echo "::group::How the checks of the $mode session ended"
cat "$dir/results.tsv"
echo "::endgroup::"

if [ -n "$broke" ]; then
  if [ "$report_broken" -eq 1 ]; then
    echo "::warning title=The emulator of the $mode session broke::$broke: that says nothing of the app, the session runs again on a new emulator."
    echo "measure-again=true" >>"$GITHUB_OUTPUT"
    exit 0
  fi
  broke_title="The emulator of the $mode session broke"
  if [ "$attempt" = again ]; then
    broke_title="$broke_title again"
  fi
  echo "::warning title=$broke_title::$broke: that says nothing of the app, run the job again."
elif [ "$status" -ne 0 ] && [ "$annotated" -eq 0 ]; then
  # The tool ended before any check failed (the install, the pairing, a tab, the memory): its error is the line that begins
  # with its name.
  tool_error="$(grep -m1 '^vfxtool measure-apk: ' "$log" | tidy 600 || true)"
  echo "::error title=The tool of the $mode session ended with status $status::${tool_error//%/%25}. See $name-measure-apk.log in the phone-e2e-android artifact."
fi
if [ "$status" -ne 0 ] || [ "$unfinished" -ne 0 ]; then
  exit 1
fi
