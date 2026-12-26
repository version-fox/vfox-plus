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

# The unit tests of mygo: with the race detector, except for the packages that start no goroutine, which run
# without it. The detector finds races between goroutines, and makes the tests of drawing several times slower:
# the tests of ui/picture alone took 17 of the 19 minutes that the whole run took on a runner of CI, and they have
# nothing for it to find. A package that is listed here is checked by TestThePackagesWithoutTheRaceDetectorStartNoGoroutine
# (shared/tooling/internal/runtask): it fails when the code of one of them starts a goroutine, and says to take it off the list.
#
#   test-mygo.sh [go test flags]
#
# The flags go to the three runs, such as -count=1: those of the packages with the race detector and of the packages without it, which
# count the coverage, and the tests that hold a frame to a time, which do not (below, where the list is what is run, whatever -run says).
# It writes mygo/coverage.out, the profile of the first two, which `vfxtool coverage` reads. The job `unit` of
# .github/workflows/mygo.yml and the task `check` of the sandbox run it, so they run the same tests.
set -uo pipefail

# The packages of mygo that run without the race detector, as their paths below mygo.
exempt=(
  ui/picture
  phone/screens
)

cd "$(dirname "${BASH_SOURCE[0]}")/../../mygo" || exit 1

module=$(go list -m)
race=()
plain=()
mapfile -t packages < <(go list ./...)
for package in "${packages[@]}"; do
  relative=${package#"$module"}
  relative=${relative#/}
  skip=
  for path in "${exempt[@]}"; do
    [ "$relative" = "$path" ] && skip=1
  done
  if [ -n "$skip" ]; then plain+=("$package"); else race+=("$package"); fi
done

# A package that was renamed or removed must not leave the list quietly: the tests of what replaced it would run without.
for path in "${exempt[@]}"; do
  found=
  for package in "${plain[@]}"; do
    [ "$package" = "$module/$path" ] && found=1
  done
  if [ -z "$found" ]; then
    echo "test-mygo.sh: $path is not a package of mygo: take it off the list of the packages without the race detector" >&2
    exit 1
  fi
done

# The race run has half an hour, as the plain one does.
status=0
rm -f coverage.race.out coverage.plain.out coverage.out
# The race detector needs the C compiler; the application is built without it.
CGO_ENABLED=1 go test -race -timeout 30m -coverprofile=coverage.race.out "$@" "${race[@]}" || status=1
# The same mode as the race run, which counts atomically, so that the two profiles are one.
go test -covermode=atomic -timeout 30m -coverprofile=coverage.plain.out "$@" "${plain[@]}" || status=1

# The tests that hold the time of a frame to a budget (the pictures, the pages of the desktop and the screens of the phone) skip under the
# race detector, which draws many times slower, and under the counters of the coverage, which slow down the code that they draw and not
# the painting of the window around it nor what the machine is measured with (the budgets stretch with those, and cannot stretch for
# the counters), so they run here, with neither. They run a package at a time (-p=1) and none of them beside another: a package that
# ran beside another would be timed with its tests on the same cores, which no budget stretches for. They are not answered from the cache
# (-count=1, which a -count of yours overrides): a time that was measured by an earlier run, which setup-go restores with the cache of the
# build on CI, would be replayed as (cached) and measure nothing here. A budget stretches for the speed of
# the machine, up to three times, and for its processors where they are fewer than the four that the application uses (twice with two;
# with one the tests skip, and a machine with more is timed with four; mygo/internal/testsupport/frametime), and is held to what it was set
# for where the machine is as quick and has four or more.
# TestTheTestsThatHoldAFrameToATimeRunWithoutTheCoverage (shared/tooling/internal/runtask) fails when a test of those packages that reads the
# time of a frame is not on the list, or does not skip first, or a name on it is not one, or the packages below are not the ones that it reads.
timed=(
  TestMeasureDrawTellsWhatAFrameCosts
  TestTheFramesOfTheOverviewAreWithinTheBudgets
  TestTheFramesOfTheOverviewComingInAreWithinTheBudgets
  TestTheFramesOfThePagesOfThePluginsAreWithinTheBudgets
  TestTheFramesOfThePagesOfThePluginsOfThePhoneAreWithinTheBudgets
  TestTheFramesOfThePartsAreWithinTheBudgets
  TestTheFramesOfThePicturesAreWithinTheBudgets
  TestTheFramesOfTheProjectsAreWithinTheBudgetsAsThePageIsShown
  TestTheFramesOfTheProjectsAreWithinTheBudgetsWhileTheirTilesAreAwake
  TestTheFramesOfTheProjectsTabAreWithinTheBudgetsAsItsRowsComeIn
  TestTheFramesOfTheProjectsTabAreWithinTheBudgetsWhileEveryTileLeans
  TestTheFramesOfTheProjectsTabAreWithinTheBudgetsWhileTheirTilesAreAwake
  TestTheFramesOfTheRhythmAreWithinTheBudgetsInEveryStateAndAtEveryEvent
  TestTheFramesOfTheSettingsAreWithinTheBudgets
  TestTheFramesOfTheSurfacesAreWithinTheBudgets
  TestTheLocksPlayedWithStayWithinTheBudgets
  TestTheOrbitFrameCostsWhatTheDocsSay
  TestTheRiseOfTheGroupsAddsNothingToAFrameOfThePageComingIn
)
pattern="^($(IFS='|'; echo "${timed[*]}"))\$"
go test -count=1 -timeout 30m -p=1 "$@" -run "$pattern" "$module/ui" "$module/ui/pages" "$module/ui/kit" "$module/ui/picture" "$module/phone/screens" || status=1

if [ -s coverage.race.out ] && [ -s coverage.plain.out ]; then
  { cat coverage.race.out; tail -n +2 coverage.plain.out; } > coverage.out
fi
rm -f coverage.race.out coverage.plain.out
exit "$status"
