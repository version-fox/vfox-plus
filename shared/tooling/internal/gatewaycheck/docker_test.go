// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package gatewaycheck

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// fakeDocker puts a program named docker first on the PATH that records how it is called and answers as Docker
// does for the commands that the image program uses. It returns the file that has the calls, a line each.
//
// Its docker stop fails unless docker wait was asked first: a container that runs with --rm is gone, and its exit
// code with it, once it has stopped. Its docker volume rm says that the volume is in use the first
// FAKE_DOCKER_VOLUME_BUSY times, as Docker does while it removes a container that used it. With FAKE_DOCKER_DELAY, a
// command named by it ("volume create 1", "run 1") makes its volume or container only after that many seconds, as the
// daemon of Docker does, which goes on with what it was asked when the client is ended. What it made is a file beside the
// calls until docker volume rm or docker rm removes it; one named ".asked" says that the command is under way, and
// one named ".made" that the daemon is done.
func fakeDocker(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake Docker is a shell script")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls.txt")
	script := `#!/bin/sh
echo "$*" >> "$FAKE_DOCKER_CALLS"
[ "$1" = wait ] && touch "$FAKE_DOCKER_CALLS.waiting"
if [ "$FAKE_DOCKER_FAIL" = "$1" ] || [ "$FAKE_DOCKER_FAIL" = "$1 $2" ]; then
  echo "docker said no to $1" >&2
  exit 1
fi
slow() {
  case "$FAKE_DOCKER_DELAY" in
    "$1 "*)
      # The daemon: a Ctrl-C does not reach it, as a background command of a script ignores it.
      ( sleep "${FAKE_DOCKER_DELAY##* }"; : > "$FAKE_DOCKER_CALLS.$2"; : > "$FAKE_DOCKER_CALLS.$2.made" ) </dev/null >/dev/null 2>&1 &
      : > "$FAKE_DOCKER_CALLS.$2.asked"
      wait $! ;;
  esac
}
case "$1" in
  volume)
    if [ "$2" = create ]; then slow "volume create" volume; echo "$3"; fi
    if [ "$2" = rm ]; then rm -f "$FAKE_DOCKER_CALLS.volume"; fi
    if [ "$2" = rm ]; then
      busy=$(cat "$FAKE_DOCKER_CALLS.busy" 2>/dev/null || echo 0)
      if [ "$busy" -lt "${FAKE_DOCKER_VOLUME_BUSY:-0}" ]; then
        echo $((busy + 1)) > "$FAKE_DOCKER_CALLS.busy"
        echo "Error response from daemon: remove $4: volume is in use - [c0ffee0123456789]" >&2
        exit 1
      fi
    fi ;;
  run) slow run container; echo "c0ffee0123456789" ;;
  rm) rm -f "$FAKE_DOCKER_CALLS.container" ;;
  port) echo "${FAKE_DOCKER_PORT:-127.0.0.1:49153}" ;;
  logs) echo "from stdout"; echo "from stderr" >&2 ;;
  wait) echo "${FAKE_DOCKER_EXIT:-0}" ;;
  stop)
    tries=0
    while [ ! -e "$FAKE_DOCKER_CALLS.waiting" ] && [ $tries -lt 100 ]; do sleep 0.05; tries=$((tries + 1)); done
    if [ ! -e "$FAKE_DOCKER_CALLS.waiting" ]; then
      echo "docker wait was not asked before the stop: the exit code is gone with the container" >&2
      exit 1
    fi
    rm -f "$FAKE_DOCKER_CALLS.waiting" ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil { //nolint:gosec // A script of the test.
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DOCKER_CALLS", calls)
	return calls
}

// callsOf are the calls of the fake Docker so far, a line each.
func callsOf(t *testing.T, file string) []string {
	t.Helper()
	content, err := os.ReadFile(file) //nolint:gosec // The file of this test.
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func TestAContainerIsRunWithAVolumeAHostNameAndAPortOnTheLoopback(t *testing.T) {
	calls := fakeDocker(t)
	program := newImage("vfox-plus-gateway:ci")
	started, err := program.start()
	if err != nil {
		t.Fatal(err)
	}
	if started.address() != "127.0.0.1:49153" {
		t.Errorf("address = %q", started.address())
	}
	if got := started.output(); !strings.Contains(got, "from stdout") || !strings.Contains(got, "from stderr") {
		t.Errorf("output = %q, want both of the outputs of the container", got)
	}
	all := callsOf(t, calls)
	run := ""
	for _, call := range all {
		if strings.HasPrefix(call, "run ") {
			run = call
		}
	}
	for _, want := range []string{
		// --rm: Docker removes a container that has stopped, also one that no run is left to remove.
		"--detach", "--rm", "--name " + program.volume + "-1", "--publish 127.0.0.1::8080", "--add-host host.docker.internal:host-gateway",
		"--volume " + program.volume + ":/home/vfoxplus/.config/vfox-plus-gateway",
	} {
		if !strings.Contains(run, want) {
			t.Errorf("run = %q, want it to have %q", run, want)
		}
	}
	if !strings.HasSuffix(run, " vfox-plus-gateway:ci") {
		t.Errorf("run = %q, want the image last", run)
	}
	if all[0] != "volume create "+program.volume {
		t.Errorf("the volume is made before the container: %v", all)
	}
	// A gateway that is started again is the same volume.
	if _, err := program.start(); err != nil {
		t.Fatal(err)
	}
	volumes := 0
	for _, call := range callsOf(t, calls) {
		if strings.HasPrefix(call, "volume create") {
			volumes++
		}
	}
	if volumes != 1 {
		t.Errorf("%d volumes were made, want 1: the gateway that is started again remembers in the same", volumes)
	}
}

func TestAContainerIsStoppedAsDockerStopsItAndMustHaveEndedWell(t *testing.T) {
	calls := fakeDocker(t)
	program := newImage("img")
	started, err := program.start()
	if err != nil {
		t.Fatal(err)
	}
	before := len(callsOf(t, calls))
	if _, err := started.stop(); err != nil {
		t.Errorf("stop = %v", err)
	}
	// The exit code is asked for with docker wait, before the stop (the fake docker stop fails otherwise), and nothing
	// is removed by hand: Docker removes the container that it stopped (--rm), and its exit code with it.
	stopping := callsOf(t, calls)[before:]
	sort.Strings(stopping)
	if want := []string{"stop --time 10 c0ffee0123456789", "wait c0ffee0123456789"}; strings.Join(stopping, ",") != strings.Join(want, ",") {
		t.Errorf("stopping called %q, want %q", stopping, want)
	}
	// So the cleanup of the image has no container to remove, only the volume.
	before = len(callsOf(t, calls))
	program.cleanup()
	if after := callsOf(t, calls)[before:]; len(after) != 1 || after[0] != "volume rm --force "+program.volume {
		t.Errorf("the cleanup after a stop called %q", after)
	}

	t.Setenv("FAKE_DOCKER_EXIT", "137")
	killed, err := newImage("img").start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := killed.stop(); err == nil || !strings.Contains(err.Error(), "code 137") {
		t.Errorf("a container that was killed: %v", err)
	}
	t.Setenv("FAKE_DOCKER_EXIT", "0")
	t.Setenv("FAKE_DOCKER_FAIL", "wait")
	unknown, err := newImage("img").start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unknown.stop(); err == nil || !strings.Contains(err.Error(), "not known") {
		t.Errorf("a container whose exit code is not known ended well: %v", err)
	}
	// A container that docker stop did not stop is the cleanup's to remove.
	t.Setenv("FAKE_DOCKER_FAIL", "stop")
	hanging := newImage("img")
	hung, err := hanging.start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hung.stop(); err == nil || !strings.Contains(err.Error(), "docker said no") {
		t.Errorf("docker stop that fails: %v", err)
	}
	t.Setenv("FAKE_DOCKER_FAIL", "")
	before = len(callsOf(t, calls))
	hanging.cleanup()
	if after := callsOf(t, calls)[before:]; len(after) != 2 || after[0] != "rm --force c0ffee0123456789" || after[1] != "volume rm --force "+hanging.volume {
		t.Errorf("the cleanup after a stop that failed called %q, want the container removed and then the volume", after)
	}
}

func TestTheCleanupRemovesTheContainersThatAreLeftAndThenTheVolume(t *testing.T) {
	calls := fakeDocker(t)
	program := newImage("img")
	if _, err := program.start(); err != nil {
		t.Fatal(err)
	}
	before := len(callsOf(t, calls))
	program.cleanup()
	after := callsOf(t, calls)[before:]
	if len(after) != 2 || after[0] != "rm --force c0ffee0123456789" || after[1] != "volume rm --force "+program.volume {
		t.Errorf("the cleanup called %q, want the container removed and then the volume", after)
	}
	// Once it has run, no container is started, as when a cleanup that a signal started meets the start of the
	// gateway again; and a second cleanup has nothing to do.
	if _, err := program.start(); !errors.Is(err, errEnding) {
		t.Errorf("a start after the cleanup: %v", err)
	}
	before = len(callsOf(t, calls))
	program.cleanup()
	if after := callsOf(t, calls)[before:]; len(after) != 0 {
		t.Errorf("a second cleanup called %q", after)
	}
}

func TestTheVolumeIsRemovedOnceNoContainerUsesIt(t *testing.T) {
	calls := fakeDocker(t)
	t.Setenv("FAKE_DOCKER_VOLUME_BUSY", "3")
	program := newImage("img")
	if _, err := program.start(); err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	defer func(real io.Writer) { warnings = real }(warnings)
	warnings = &said
	program.cleanup()
	removals := 0
	for _, call := range callsOf(t, calls) {
		if call == "volume rm --force "+program.volume {
			removals++
		}
	}
	if removals != 4 || said.Len() != 0 {
		t.Errorf("the volume was asked to be removed %d times, want 4: three while a container used it and one that worked; said %q", removals, said.String())
	}
}

func TestAVolumeThatStaysInUseIsSaid(t *testing.T) {
	fakeDocker(t)
	t.Setenv("FAKE_DOCKER_VOLUME_BUSY", "1000")
	defer func(real time.Duration) { volumeGrace = real }(volumeGrace)
	volumeGrace = 500 * time.Millisecond
	var said strings.Builder
	defer func(real io.Writer) { warnings = real }(warnings)
	warnings = &said
	program := newImage("img")
	if _, err := program.start(); err != nil {
		t.Fatal(err)
	}
	program.cleanup()
	if !strings.Contains(said.String(), "the volume "+program.volume+" is left") || !strings.Contains(said.String(), "in use") {
		t.Errorf("said %q, want the volume that is left and why", said.String())
	}
}

func TestWhatAContainerPrintedIsKeptOnceItIsGone(t *testing.T) {
	fakeDocker(t)
	started, err := newImage("img").start()
	if err != nil {
		t.Fatal(err)
	}
	if got := started.output(); !strings.Contains(got, "from stdout") {
		t.Fatalf("output = %q", got)
	}
	// Docker has removed the container that ended (--rm), and its logs with it.
	t.Setenv("FAKE_DOCKER_FAIL", "logs")
	if got := started.output(); !strings.Contains(got, "from stdout") || !strings.Contains(got, "from stderr") {
		t.Errorf("output = %q, want what the container printed before it was gone", got)
	}
}

func TestWhatDockerCannotDoIsSaid(t *testing.T) {
	calls := fakeDocker(t)
	t.Setenv("FAKE_DOCKER_FAIL", "volume create")
	if _, err := newImage("img").start(); err == nil || !strings.Contains(err.Error(), "docker said no") {
		t.Errorf("a volume that cannot be made: %v", err)
	}
	t.Setenv("FAKE_DOCKER_FAIL", "run")
	failing := newImage("no-such-image")
	if _, err := failing.start(); err == nil || !strings.Contains(err.Error(), "docker said no to run") {
		t.Errorf("an image that cannot run: %v", err)
	}
	// A container that Docker made all the same, without saying its ID, is removed by its name.
	if got := callsOf(t, calls); got[len(got)-1] != "rm --force "+failing.volume+"-1" {
		t.Errorf("after a run that failed, Docker was asked %q, want the container removed by its name", got[len(got)-1])
	}
	failing.cleanup()
	last := callsOf(t, calls)
	if got := last[len(last)-1]; got != "volume rm --force "+failing.volume {
		t.Errorf("the volume that was made is removed, got %q", got)
	}

	// A container that was started and whose port is not known is not left running.
	t.Setenv("FAKE_DOCKER_FAIL", "port")
	if _, err := newImage("img").start(); err == nil {
		t.Error("a container without a port started")
	}
	t.Setenv("FAKE_DOCKER_FAIL", "")
	t.Setenv("FAKE_DOCKER_PORT", "garbage")
	if _, err := newImage("img").start(); err == nil || !strings.Contains(err.Error(), "garbage") {
		t.Errorf("a port that is not one: %v", err)
	}
	removed := 0
	for _, call := range callsOf(t, calls) {
		if call == "rm --force c0ffee0123456789" {
			removed++
		}
	}
	if removed != 2 {
		t.Errorf("%d containers were removed, want the 2 that could not be used", removed)
	}
}

func TestAnImageThatNeverRanLeavesNoVolumeToRemove(t *testing.T) {
	calls := fakeDocker(t)
	newImage("img").cleanup()
	if all := callsOf(t, calls); len(all) != 0 {
		t.Errorf("cleanup called Docker: %v", all)
	}
}

func TestAPortOfASecondFamilyOfAddressesIsNotTakenForTheFirst(t *testing.T) {
	fakeDocker(t)
	// docker port prints a line for each family of addresses that the port is published on.
	t.Setenv("FAKE_DOCKER_PORT", "127.0.0.1:49153\n[::1]:49153")
	started, err := newImage("img").start()
	if err != nil {
		t.Fatal(err)
	}
	if started.address() != "127.0.0.1:49153" {
		t.Errorf("address = %q", started.address())
	}
}
