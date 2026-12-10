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

package display

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestParseBusPID(t *testing.T) {
	const output = "DBUS_SESSION_BUS_ADDRESS='unix:path=/run/bus,guid=1';\n" +
		"export DBUS_SESSION_BUS_ADDRESS;\n" +
		"DBUS_SESSION_BUS_PID=4321;\n" +
		"export DBUS_SESSION_BUS_PID;\n"
	cases := []struct {
		name  string
		input string
		want  int
	}{
		{"as dbus-launch prints it", output, 4321},
		{"quoted", "DBUS_SESSION_BUS_PID='77';\n", 77},
		{"no pid", "DBUS_SESSION_BUS_ADDRESS='unix:path=/run/bus';\n", 0},
		{"not a number", "DBUS_SESSION_BUS_PID=soon;\n", 0},
		// A signal to these would reach the init process, every process of the group, or every process there is.
		{"the init process", "DBUS_SESSION_BUS_PID=1;\n", 0},
		{"the group of this process", "DBUS_SESSION_BUS_PID=0;\n", 0},
		{"every process", "DBUS_SESSION_BUS_PID=-1;\n", 0},
		{"empty", "", 0},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseBusPID([]byte(tt.input)); got != tt.want {
				t.Errorf("parseBusPID(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

// The fake tools do what Start relies on of the real ones. Xvfb is given its display, and writes the number of the display
// that it took to the descriptor that -displayfd names when it listens, and stays until it is asked to end; dbus-launch leaves
// a daemon running, which is no child of anybody, and prints how to reach it once the daemon is up, as the real one waits
// until its daemon says its address. Each says what happens to it in the log, a line each, and the environment of the test
// tells it what to do:
//
//	FAKE_XVFB_DISPLAY       the number that the fake Xvfb says, instead of the one that it was given
//	FAKE_XVFB_TAKEN         the numbers of the displays that are taken: on one of them it ends at once, as Xvfb does
//	FAKE_XVFB_DELAY         seconds that it takes to listen
//	FAKE_XVFB_SILENT        it never says that it listens
//	FAKE_XVFB_EXIT          it ends at once with this status, after printing FAKE_XVFB_SAY to its error output
//	FAKE_XVFB_IGNORE_TERM   it does not end when it is asked to
//	FAKE_BUS_NO_ADDRESS     dbus-launch leaves its daemon running and prints no address
//	FAKE_BUS_DELAY          seconds that dbus-launch takes to print, once its daemon is up
const (
	fakeXvfb = `#!/bin/sh
echo "Xvfb $*" >> "$FAKE_LOG"
display=$1
fd=
while [ $# -gt 0 ]; do
  case "$1" in -displayfd) fd=$2; shift ;; esac
  shift
done
number=${display#:}
case " $FAKE_XVFB_TAKEN " in *" $number "*) echo "Cannot establish any listening sockets" >&2; exit 1 ;; esac
[ -n "$FAKE_XVFB_SAY" ] && echo "$FAKE_XVFB_SAY" >&2
[ -n "$FAKE_XVFB_EXIT" ] && exit "$FAKE_XVFB_EXIT"
echo "$$" > "$FAKE_DIR/xvfb.pid"
if [ -n "$FAKE_XVFB_IGNORE_TERM" ]; then trap '' TERM; else trap 'echo "Xvfb ended" >> "$FAKE_LOG"; exit 0' TERM; fi
sleep "${FAKE_XVFB_DELAY:-0}"
if [ -z "$FAKE_XVFB_SILENT" ] && [ -n "$fd" ]; then eval "echo ${FAKE_XVFB_DISPLAY:-$number} >&$fd"; fi
while :; do sleep 0.05; done
`
	// The daemon is up once it has set its trap. Before, dbus-launch printed its number at once, and a Stop that came
	// before the daemon set its trap ended it without a word in the log, on a busy machine: 15 of 16,000 runs.
	fakeDbusLaunch = `#!/bin/sh
echo "dbus-launch $*" >> "$FAKE_LOG"
up="$FAKE_DIR/bus.$$.up"
( trap 'echo "bus ended" >> "$FAKE_LOG"; exit 0' TERM; : > "$up"; while :; do sleep 0.05; done ) >/dev/null 2>&1 </dev/null &
echo "$!" > "$FAKE_DIR/bus.pid"
waited=0
while [ ! -e "$up" ] && [ $waited -lt 1000 ]; do sleep 0.01; waited=$((waited + 1)); done
echo "bus up" >> "$FAKE_LOG"
sleep "${FAKE_BUS_DELAY:-0}"
[ -n "$FAKE_BUS_NO_ADDRESS" ] || echo "DBUS_SESSION_BUS_ADDRESS='unix:path=/fake/bus,guid=1';"
echo "export DBUS_SESSION_BUS_ADDRESS;"
echo "DBUS_SESSION_BUS_PID=$!;"
echo "export DBUS_SESSION_BUS_PID;"
`
)

// fakeTools puts the fake Xvfb and the fake dbus-launch first on the PATH, and returns the log. The displays that are
// there are none: the lock and the socket of a display are looked for in directories of the test.
func fakeTools(t *testing.T) *fakeLog {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools are shell scripts")
	}
	dir := t.TempDir()
	for name, script := range map[string]string{"Xvfb": fakeXvfb, "dbus-launch": fakeDbusLaunch} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil { //nolint:gosec // A script of the test.
			t.Fatal(err)
		}
	}
	log := &fakeLog{dir: dir, path: filepath.Join(dir, "log.txt")}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DIR", dir)
	t.Setenv("FAKE_LOG", log.path)
	locks, sockets := lockDir, socketDir
	t.Cleanup(func() { lockDir, socketDir = locks, sockets })
	lockDir, socketDir = t.TempDir(), filepath.Join(t.TempDir(), "X11-unix")
	// The bus daemon of the fake dbus-launch is nobody's child, and Stop asks it to end without waiting for it, as it
	// does the real one: it says that it ended into the log in dir a moment later, which raced the removal of dir and
	// failed the test that had passed. So once a test has stopped what it started, it waits until every daemon has
	// said so. The cleanups of a test run last first: this one, made before the test makes its Stop one, runs after it.
	t.Cleanup(func() { log.waitForTheBuses(t) })
	return log
}

// fakeLog is what the fake tools say happens to them.
type fakeLog struct {
	dir  string
	path string
}

func (l *fakeLog) lines() []string {
	content, err := os.ReadFile(l.path)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func (l *fakeLog) has(line string) bool {
	for _, got := range l.lines() {
		if got == line {
			return true
		}
	}
	return false
}

// say waits for a line of the log: the fake tools end a moment after they are asked to.
func (l *fakeLog) say(t *testing.T, line string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if l.has(line) {
			return
		}
	}
	t.Fatalf("the log never says %q: %q", line, l.lines())
}

// waitForTheBuses waits until every bus daemon that the fake dbus-launch started has said that it ended, for ten seconds
// at most: the daemons of a test are all asked to end by then.
func (l *fakeLog) waitForTheBuses(t *testing.T) {
	t.Helper()
	launched, ended := 0, 0
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		launched, ended = 0, 0
		for _, line := range l.lines() {
			switch {
			case strings.HasPrefix(line, "dbus-launch"):
				launched++
			case line == "bus ended":
				ended++
			}
		}
		if ended >= launched {
			return
		}
	}
	t.Errorf("%d of the %d bus daemons of the fake dbus-launch did not end: %q", launched-ended, launched, l.lines())
}

// starts are the lines of the log that say how Xvfb was started, in order.
func (l *fakeLog) starts() []string {
	var starts []string
	for _, line := range l.lines() {
		if strings.HasPrefix(line, "Xvfb :") {
			starts = append(starts, line)
		}
	}
	return starts
}

// xvfbPID is the process of the fake Xvfb that listened last.
func (l *fakeLog) xvfbPID(t *testing.T) int {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(l.dir, "xvfb.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

// gone says whether there is no process with that number: the fake Xvfb is a child of the test, and has been
// reaped by the time that Stop returns.
func gone(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return true
	}
	return process.Signal(syscall.Signal(0)) != nil
}

func TestStartTakesTheFirstFreeDisplayAndStopEndsWhatStartStarted(t *testing.T) {
	log := fakeTools(t)
	d, err := Start("", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Stop)
	// Not the fixed :42, which a second run, or somebody else's display, was in the way of.
	if d.Name != ":99" || d.BusAddress != "unix:path=/fake/bus,guid=1" {
		t.Errorf("display %q, bus %q", d.Name, d.BusAddress)
	}
	if starts := log.starts(); len(starts) != 1 || starts[0] != "Xvfb :99 -displayfd 3 -nolisten tcp -screen 0 "+DefaultScreen {
		t.Errorf("Xvfb was started as %q", starts)
	}
	if !log.has("dbus-launch --sh-syntax") {
		t.Errorf("the bus was not launched: %q", log.lines())
	}
	if got := d.Environ(); len(got) != 2 || got[0] != "DISPLAY=:99" || got[1] != "DBUS_SESSION_BUS_ADDRESS=unix:path=/fake/bus,guid=1" {
		t.Errorf("Environ() = %q", got)
	}

	// Stop ends the display and the bus daemon, which nobody else would: dbus-launch has returned, and the daemon
	// goes on until somebody ends it.
	pid := log.xvfbPID(t)
	d.Stop()
	log.say(t, "Xvfb ended")
	log.say(t, "bus ended")
	if !gone(pid) {
		t.Errorf("Xvfb (%d) is still there when Stop has returned", pid)
	}
	d.Stop() // A second Stop does nothing, and does not fail.
	(*Display)(nil).Stop()
}

func TestStartLeavesTheDisplaysThatAreInUse(t *testing.T) {
	log := fakeTools(t)
	// The lock of a server that started by itself, and the socket of one that did not leave a lock.
	if err := os.WriteFile(filepath.Join(lockDir, ".X99-lock"), []byte("       1234\n"), 0o644); err != nil { //nolint:gosec // A file of the test.
		t.Fatal(err)
	}
	if err := os.MkdirAll(socketDir, 0o755); err != nil { //nolint:gosec // A directory of the test.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(socketDir, "X100"), nil, 0o644); err != nil { //nolint:gosec // A file of the test.
		t.Fatal(err)
	}
	d, err := Start("", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Stop)
	if starts := log.starts(); d.Name != ":101" || len(starts) != 1 || !strings.HasPrefix(starts[0], "Xvfb :101 ") {
		t.Errorf("display %q after %q, want the first that has neither a lock nor a socket", d.Name, starts)
	}
}

func TestStartMovesOnToTheNextDisplayWhenXvfbEndsBecauseItIsTaken(t *testing.T) {
	log := fakeTools(t)
	// Two servers that leave no lock and no socket that a file shows, as one that started with -displayfd does not.
	t.Setenv("FAKE_XVFB_TAKEN", "99 100")
	d, err := Start("", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Stop)
	if d.Name != ":101" {
		t.Errorf("display %q, want the first that was free", d.Name)
	}
	starts := log.starts()
	if len(starts) != 3 || !strings.HasPrefix(starts[0], "Xvfb :99 ") || !strings.HasPrefix(starts[1], "Xvfb :100 ") || !strings.HasPrefix(starts[2], "Xvfb :101 ") {
		t.Errorf("Xvfb was started as %q", starts)
	}
}

func TestStartUsesTheDisplayThatXvfbSays(t *testing.T) {
	fakeTools(t)
	t.Setenv("FAKE_XVFB_DISPLAY", "5")
	d, err := Start("1024x768x24", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Stop)
	if d.Name != ":5" {
		t.Errorf("display %q, want the one that Xvfb said", d.Name)
	}
}

func TestStartWaitsUntilXvfbListens(t *testing.T) {
	fakeTools(t)
	t.Setenv("FAKE_XVFB_DELAY", "1.2")
	started := time.Now()
	d, err := Start("", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Stop)
	if took := time.Since(started); took < time.Second {
		t.Errorf("Start returned after %v, before the server that takes 1.2 s had said that it listens", took)
	}
}

func TestStartSaysWhyXvfbCannotStartAndGivesUpAfterTenDisplays(t *testing.T) {
	log := fakeTools(t)
	t.Setenv("FAKE_XVFB_EXIT", "1")
	t.Setenv("FAKE_XVFB_SAY", "Fatal server error: no screens found")
	started := time.Now()
	d, err := Start("", nil)
	if err == nil {
		d.Stop()
		t.Fatal("a display that never listened was started")
	}
	if !strings.Contains(err.Error(), "exit status 1") || !strings.Contains(err.Error(), "no screens found") ||
		!strings.Contains(err.Error(), "any of 10 displays") {
		t.Errorf("Start = %v, want how Xvfb ended, what it printed and that ten displays were tried", err)
	}
	if starts := log.starts(); len(starts) != 10 {
		t.Errorf("Xvfb was started %d times, want 10: %q", len(starts), starts)
	}
	if took := time.Since(started); took > 30*time.Second {
		t.Errorf("servers that had ended were waited for %v", took)
	}
	if log.has("dbus-launch --sh-syntax") {
		t.Errorf("a bus was launched for a display that is not there: %q", log.lines())
	}
}

func TestStartGivesUpOnAnXvfbThatNeverListensAndEndsIt(t *testing.T) {
	log := fakeTools(t)
	t.Setenv("FAKE_XVFB_SILENT", "1")
	defer func(real time.Duration) { listenTimeout = real }(listenTimeout)
	listenTimeout = 300 * time.Millisecond
	d, err := Start("", nil)
	if err == nil {
		d.Stop()
		t.Fatal("a display that never listened was started")
	}
	if !strings.Contains(err.Error(), "did not say that it listens within 300ms") {
		t.Errorf("Start = %v", err)
	}
	// A server that hangs is no server that found its display taken: another is not started.
	if starts := log.starts(); len(starts) != 1 {
		t.Errorf("Xvfb was started %d times, want 1: %q", len(starts), starts)
	}
	log.say(t, "Xvfb ended")
	if pid := log.xvfbPID(t); !gone(pid) {
		t.Errorf("Xvfb (%d) is still there after Start gave up", pid)
	}
}

func TestStartEndsTheDisplayWhenTheBusCannotBeLaunched(t *testing.T) {
	log := fakeTools(t)
	d, err := Start("", func() ([]byte, error) { return nil, errors.New("no dbus-launch for tester") })
	if err == nil {
		d.Stop()
		t.Fatal("a display without a bus was started")
	}
	if !strings.Contains(err.Error(), "dbus-launch: no dbus-launch for tester") {
		t.Errorf("Start = %v", err)
	}
	log.say(t, "Xvfb ended")
	if pid := log.xvfbPID(t); !gone(pid) {
		t.Errorf("Xvfb (%d) is still there after Start failed", pid)
	}
}

func TestStartEndsTheDisplayAndTheBusWhenTheOutputOfTheBusHasNoAddress(t *testing.T) {
	log := fakeTools(t)
	t.Setenv("FAKE_BUS_NO_ADDRESS", "1")
	d, err := Start("", nil)
	if err == nil {
		d.Stop()
		t.Fatal("a display without a bus address was started")
	}
	if !strings.Contains(err.Error(), "no DBUS_SESSION_BUS_ADDRESS") {
		t.Errorf("Start = %v", err)
	}
	// The daemon was started all the same: it is stopped with the display.
	log.say(t, "bus ended")
	log.say(t, "Xvfb ended")
}

func TestStopKillsAnXvfbThatDoesNotEnd(t *testing.T) {
	log := fakeTools(t)
	t.Setenv("FAKE_XVFB_IGNORE_TERM", "1")
	defer func(real time.Duration) { stopGrace = real }(stopGrace)
	stopGrace = 300 * time.Millisecond
	d, err := Start("", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Stop)
	pid := log.xvfbPID(t)
	stopped := time.Now()
	d.Stop()
	if took := time.Since(stopped); took < 250*time.Millisecond || took > 10*time.Second {
		t.Errorf("Stop took %v, want the grace of 300 ms and then the kill", took)
	}
	if !gone(pid) {
		t.Errorf("Xvfb (%d) is still there when Stop has returned", pid)
	}
}

// listensOn says whether a display accepts connections: on the socket of its file, or on the abstract socket of the
// same name, which is the one that a system that cannot make the file (WSLg mounts the directory read-only) has.
func listensOn(name string) bool {
	socket := "/tmp/.X11-unix/X" + strings.TrimPrefix(name, ":")
	for _, address := range []string{socket, "@" + socket} {
		if connection, err := net.Dial("unix", address); err == nil {
			_ = connection.Close()
			return true
		}
	}
	return false
}

// A real Xvfb, when the computer has one: it listens when Start returns, two of them do not share a display, and the
// display is gone when Stop returns.
func TestARealXvfbListensWhenStartReturnsAndTwoOfThemDoNotShareADisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the sockets of the displays are those of Linux")
	}
	if _, err := exec.LookPath("Xvfb"); err != nil {
		t.Skip("no Xvfb on this computer")
	}
	// The session bus is not what this test is about: its launcher makes no daemon.
	noBus := func() ([]byte, error) {
		return []byte("DBUS_SESSION_BUS_ADDRESS='unix:path=/nonexistent';\n"), nil
	}
	var displays []*Display
	names := map[string]bool{}
	for range 2 {
		d, err := Start("", noBus)
		if err != nil {
			t.Fatal(err)
		}
		defer d.Stop()
		displays = append(displays, d)
		if !strings.HasPrefix(d.Name, ":") || names[d.Name] {
			t.Fatalf("display %q, after %v", d.Name, names)
		}
		names[d.Name] = true
		// It accepts connections now, with no wait: that is what its word means.
		if !listensOn(d.Name) {
			t.Fatalf("Xvfb said that it listens on %s, which it does not", d.Name)
		}
	}
	for _, d := range displays {
		d.Stop()
		if listensOn(d.Name) {
			t.Errorf("%s still listens after Stop", d.Name)
		}
	}
}

// alive says whether a process runs: one that has ended and is not reaped yet, as the daemon of a bus is where nothing
// reaps what it adopts, does not.
func alive(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat") //nolint:gosec // A process of this test.
	if err != nil {
		return false
	}
	// "pid (name) S ...": the name may have spaces and brackets in it, so the state is what follows the last bracket.
	rest := string(stat[strings.LastIndex(string(stat), ")")+1:])
	return !strings.HasPrefix(strings.TrimSpace(rest), "Z")
}

// A real Xvfb and a real dbus-launch, when the computer has them: the daemon that dbus-launch leaves behind is
// ended with the display, which is what a run of `vfxtool smoke-test` left running on the computer of a developer.
func TestARealBusDaemonIsEndedWithTheDisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the processes are looked at in /proc")
	}
	for _, tool := range []string{"Xvfb", "dbus-launch"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s on this computer", tool)
		}
	}
	d, err := Start("", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Stop()
	if d.busPID <= 1 || !alive(d.busPID) || d.BusAddress == "" {
		t.Fatalf("the bus daemon %d (%q) does not run after Start", d.busPID, d.BusAddress)
	}
	pid := d.busPID
	d.Stop()
	for deadline := time.Now().Add(10 * time.Second); alive(pid) && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
	}
	if alive(pid) {
		t.Errorf("the bus daemon %d still runs after Stop", pid)
	}
}

func TestParseBusAddress(t *testing.T) {
	// Lines as `dbus-launch --sh-syntax` prints them: one statement per line.
	const output = "DBUS_SESSION_BUS_ADDRESS='unix:path=/run/bus,guid=1';\n" +
		"export DBUS_SESSION_BUS_ADDRESS;\n" +
		"DBUS_SESSION_BUS_PID=123;\n" +
		"export DBUS_SESSION_BUS_PID;\n"
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"quoted", output, "unix:path=/run/bus,guid=1"},
		{"unquoted", "DBUS_SESSION_BUS_ADDRESS=unix:abstract=/tmp/bus;\n", "unix:abstract=/tmp/bus"},
		{"ignores other variables", "DBUS_SESSION_BUS_PID=123;\n", ""},
		{"ignores garbage", "not an assignment\n", ""},
		{"empty", "", ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseBusAddress([]byte(tt.input)); got != tt.want {
				t.Errorf("parseBusAddress(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestDisplayEnviron(t *testing.T) {
	d := &Display{Name: ":42", BusAddress: "unix:path=/run/bus"}
	got := d.Environ()
	want := []string{"DISPLAY=:42", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/bus"}
	if len(got) != len(want) {
		t.Fatalf("Environ() = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Environ()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
