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

package measureapk

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCommandTimeoutIsShortForWhatLooksAtADeviceAndForItsLog(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want time.Duration
	}{
		{[]string{"get-state"}, probeTimeout},
		{[]string{"shell", "true"}, probeTimeout},
		{[]string{"logcat", "-d", "-v", "threadtime"}, logcatTimeout},
		{[]string{"logcat", "-c"}, logcatTimeout},
		{[]string{"shell", "uiautomator dump /sdcard/x.xml"}, adbTimeout},
		{[]string{"install", "-r", "phone.apk"}, adbTimeout},
		{[]string{"exec-out", "screencap", "-p"}, adbTimeout},
	} {
		if got := commandTimeout(tc.args); got != tc.want {
			t.Errorf("commandTimeout(%v) = %s, want %s", tc.args, got, tc.want)
		}
	}
	// The log of a device that does not answer was waited for two minutes, which a run that had ended did not need: 20 seconds.
	if logcatTimeout != 20*time.Second {
		t.Errorf("the log of the device is read in %s, want 20s", logcatTimeout)
	}
	// And none of them is longer than adbTimeout, which a test (or a run on a device that is slow) may shorten.
	shorter := adbTimeout
	adbTimeout = time.Second
	t.Cleanup(func() { adbTimeout = shorter })
	if got := commandTimeout([]string{"logcat", "-d"}); got != time.Second {
		t.Errorf("commandTimeout(logcat) = %s with adbTimeout %s, want it to be no longer", got, adbTimeout)
	}
}

// TestTheLogOfADeviceThatDoesNotAnswerIsGivenUpInsteadOfWaitedFor is the read of the log after a run: adb waited for the device
// ("- waiting for device -") until the time of a command was out.
func TestTheLogOfADeviceThatDoesNotAnswerIsGivenUpInsteadOfWaitedFor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the adb of the test is a script")
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "adb"), []byte("#!/bin/sh\necho '- waiting for device -' >&2\nexec sleep 60\n"), 0o700); err != nil { //nolint:gosec // The adb of the test.
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	timeout := logcatTimeout
	logcatTimeout = 200 * time.Millisecond
	t.Cleanup(func() { logcatTimeout = timeout })
	started := time.Now()
	_, err := runAdbOn("emulator-5554", "logcat", "-d", "-v", "threadtime")
	if !errors.Is(err, errNoAnswer) || !strings.Contains(err.Error(), "waiting for device") || !strings.Contains(err.Error(), "200ms") {
		t.Errorf("runAdbOn = %v, want no answer in the time of the log, with what adb said", err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("the read of the log took %s", took)
	}
	// What waits for a device is a device that is gone.
	if !lostLike(err) {
		t.Errorf("an error that is no answer, with %q, is not taken for one of a device that is gone", err)
	}
}

func TestLostLikeIsTheWordingOfAMissingDeviceAndOfACommandThatDidNotEnd(t *testing.T) {
	for _, tc := range []struct {
		err  string
		want bool
	}{
		{"adb shell: exit status 1: adb: device 'emulator-5554' not found", true},
		{"adb get-state: exit status 1: error: device 'emulator-5554' not found", true},
		{"adb shell: exit status 1: error: device offline", true},
		{"adb shell: exit status 1: error: no devices/emulators found", true},
		{"adb shell: exit status 255: error: closed", true},
		{"adb logcat: the device did not answer in time (20s): - waiting for device -", true},
		{"adb shell: exit status 1", false},
		{"adb install: exit status 1: Failure [INSTALL_FAILED_VERSION_DOWNGRADE]", false},
		{"adb shell: exit status 1: Error: Activity not started", false},
	} {
		if got := lostLike(errors.New(tc.err)); got != tc.want {
			t.Errorf("lostLike(%q) = %t, want %t", tc.err, got, tc.want)
		}
	}
	if !lostLike(errNoAnswer) {
		t.Error("a command that did not end in time is not taken for one of a device that is gone")
	}
}

// died has the device end when the tap is made, and notes when, for the tests that measure what the run did after it.
type died struct {
	at       time.Time
	commands int
}

func (x *died) on(d *fakeDevice, then func(string)) func(string) {
	return func(tap string) {
		if then != nil {
			then(tap)
		}
		if x.commands == 0 && tap == pickTap {
			d.gone, x.at, x.commands = true, d.clock, len(d.commands)
		}
	}
}

// TestARunWhoseEmulatorEndsInTheMiddleOfTheCheckIsOverAtOnce is the emulator of CI that crashed 63 seconds into the plan: each wait
// took the missing device for a screen that was not there yet and waited its minute and a half for it, the palette after it did the
// same, and the log of the device waited two minutes more. The run now says that the emulator no longer answers within seconds, and
// goes no further than the check that it was in.
func TestARunWhoseEmulatorEndsInTheMiddleOfTheCheckIsOverAtOnce(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	sc.m.now = "pairing"
	sc.m.screens["pairing"] = coverScreen("Pair with the computer", "")
	d := &fakeDevice{machine: sc.m}
	var x died
	sc.m.tapped = x.on(d, sc.m.tapped)
	_, output, _, err := pairedRunOn(t, d, func(c *config) { c.checkPlan, c.checkPalette = true, true })
	if !errors.Is(err, errEmulatorBroke) {
		t.Fatalf("measure = %v, want the error of an emulator that is gone\n%s", err, output)
	}
	if !strings.Contains(err.Error(), "the emulator no longer answers") || !strings.Contains(err.Error(), "device 'emulator-5554' not found") {
		t.Errorf("the error %q does not say that the emulator no longer answers, and why", err)
	}
	if x.commands == 0 {
		t.Fatal("the device was not ended: the plugin was not picked")
	}
	// It took the looks at the device, which are two seconds apart, and the wait of the screen that it was in: not the minute and a half
	// of a wait, nor the three of a plan, a palette and a log.
	if took := d.clock.Sub(x.at); took > 15*time.Second {
		t.Errorf("the run went on for %s after the emulator ended, want a few seconds", took)
	}
	// The commands that were run after: the screens that were asked for, the looks, and nothing of the palette.
	if after := len(d.commands) - x.commands; after > 20 {
		t.Errorf("%d commands were run after the emulator ended, want a few: %q", after, d.commands[x.commands:])
	}
	for _, command := range d.commands[x.commands:] {
		if strings.Contains(command, "keycombination") || strings.Contains(command, "input text") || strings.HasPrefix(command, "logcat") {
			t.Errorf("the run went on after the emulator ended with %q", command)
		}
	}
	if !strings.Contains(output, "plan: START") || strings.Contains(output, "plan: PASS") || strings.Contains(output, "palette: START") {
		t.Errorf("the output has the plan as the check that the emulator ended in, and not the palette:\n%s", output)
	}
	// The check says how it ended, as one that fails does, and the error names it.
	if !strings.Contains(output, "\nplan: FAIL: the emulator no longer answers: ") || !strings.HasPrefix(err.Error(), "plan: the emulator no longer answers") {
		t.Errorf("the plan does not end with a FAIL line that says that the emulator no longer answers, or the error does not name it (%v):\n%s", err, output)
	}
	// Said once by the tool as the emulator went, at the start of a line (the FAIL line of the check has the words too).
	if got := strings.Count(output, "\nthe emulator no longer answers"); got != 1 {
		t.Errorf("the output says that the emulator no longer answers %d times as it went, want once:\n%s", got, output)
	}
	if d.clock.Sub(x.at) > 0 && strings.Contains(output, "putting the device back") {
		t.Errorf("the run says that it put back what it changed of a device that is gone:\n%s", output)
	}
}

// TestADeviceThatAdbKnowsAndThatRunsNothingIsGoneToo is the emulator that froze: it is listed, and no command that it is given ends.
func TestADeviceThatAdbKnowsAndThatRunsNothingIsGoneToo(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	sc.m.now = "pairing"
	sc.m.screens["pairing"] = coverScreen("Pair with the computer", "")
	d := &fakeDevice{machine: sc.m}
	sc.m.tapped = func(tap string) {
		if tap == pickTap {
			d.hung = true
		}
	}
	_, output, _, err := pairedRunOn(t, d, func(c *config) { c.checkPlan = true })
	if !errors.Is(err, errEmulatorBroke) || !strings.Contains(err.Error(), "adb knows the device and it runs no command") {
		t.Fatalf("measure = %v, want the error of an emulator that is listed and runs nothing\n%s", err, output)
	}
	if got := strings.Count(output, "\nthe emulator no longer answers"); got != 1 {
		t.Errorf("the output says that the emulator no longer answers %d times as it went, want once:\n%s", got, output)
	}
	if !strings.Contains(output, "\nplan: FAIL: the emulator no longer answers: ") {
		t.Errorf("the plan does not end with a FAIL line that says that the emulator no longer answers:\n%s", output)
	}
}

// TestADeviceThatDropsForAMomentIsNotGone is the connection of adb to a device that goes and comes back, as one does while Android
// starts again: the second look finds it there, and the run goes on with the error of the command that it was making.
func TestADeviceThatDropsForAMomentIsNotGone(t *testing.T) {
	d := &fakeDevice{blips: 1}
	s := d.session()
	flaky := 1
	inner := s.adb
	s.adb = func(args ...string) ([]byte, error) {
		if strings.HasPrefix(strings.Join(args, " "), "shell input tap") && flaky > 0 {
			flaky--
			return nil, errors.New("adb shell: exit status 255: error: closed")
		}
		return inner(args...)
	}
	s.watch()
	if _, err := s.adb("shell", "input tap 1 1"); err == nil || errors.Is(err, errEmulatorBroke) {
		t.Fatalf("the command that the connection dropped under gave %v, want its own error", err)
	}
	if err := s.gone(); err != nil {
		t.Fatalf("the device is gone after a drop that the second look found it back from: %v", err)
	}
	if _, err := s.adb("shell", "input tap 1 1"); err != nil {
		t.Errorf("the command after the drop failed: %v", err)
	}
	s.sleep(time.Second)
	if d.blips != 0 {
		t.Errorf("the device was looked at %d times fewer than the drop lasted", d.blips)
	}
}

// TestACommandThatFailsOnADeviceThatIsThereIsNoDeviceGone is the failure that most commands have: the device ran the command, and it
// did not end well.
func TestACommandThatFailsOnADeviceThatIsThereIsNoDeviceGone(t *testing.T) {
	d := &fakeDevice{fails: map[string]bool{"shell pm grant dev.vfox.vfoxplus x": true}}
	s := d.session()
	s.watch()
	before := len(d.commands)
	if _, err := s.adb("shell", "pm", "grant", "dev.vfox.vfoxplus", "x"); err == nil || errors.Is(err, errEmulatorBroke) {
		t.Fatalf("the failing command gave %v, want its own error", err)
	}
	if got := len(d.commands) - before; got != 1 {
		t.Errorf("%d commands were run for one that failed on a device that is there, want 1: %q", got, d.commands[before:])
	}
}

func TestOnceTheDeviceIsGoneNoCommandIsRunAndTheNextWaitLeavesTheRun(t *testing.T) {
	d := &fakeDevice{gone: true}
	var output strings.Builder
	s := d.session()
	s.log = &output
	s.watch()
	_, err := s.adb("shell", "input tap 1 1")
	if !errors.Is(err, errEmulatorBroke) {
		t.Fatalf("adb = %v, want the emulator that is gone", err)
	}
	asked := len(d.commands)
	if _, again := s.adb("shell", "input tap 2 2"); !errors.Is(again, errEmulatorBroke) || len(d.commands) != asked {
		t.Errorf("the command after it gave %v, and %d commands were run, want the same error with none", again, len(d.commands)-asked)
	}
	// A wait is left with the panic that measure recovers; what is waited for while it unwinds is not.
	func() {
		defer func() {
			r := recover()
			ended, ok := r.(abort)
			if !ok || !errors.Is(ended.err, errEmulatorBroke) {
				t.Errorf("the wait ended with %v, want the abort of the run", r)
			}
		}()
		s.sleep(time.Minute)
		t.Error("the wait was waited out")
	}()
	waited := d.clock
	s.sleep(time.Minute)
	if !d.clock.Equal(waited) {
		t.Error("a wait of the clean-up after the abort was waited")
	}
	if got := strings.Count(output.String(), "the emulator no longer answers"); got != 1 {
		t.Errorf("the log says that the emulator no longer answers %d times, want once:\n%s", got, output.String())
	}
	// There is nothing to put back on it.
	s.changes = append(s.changes, &change{args: []string{"shell", "svc wifi enable"}})
	if err := s.putBack(); err != nil {
		t.Errorf("putBack = %v, want nothing said of a device that is gone", err)
	}
	if got := d.commands[asked:]; len(got) != 0 {
		t.Errorf("the run put back with %q a device that is gone", got)
	}
}

// TestMeasureOnlyTakesTheAbortOfTheWaitsForItsOwn is a panic of another kind, which is not hidden.
func TestMeasureOnlyTakesTheAbortOfTheWaitsForItsOwn(t *testing.T) {
	d := &fakeDevice{}
	s := d.session()
	s.badging = func(string, string) (string, string, error) { panic("something else") }
	defer func() {
		if r := recover(); r != "something else" {
			t.Errorf("measure ended with %v, want the panic that was not its own", r)
		}
	}()
	_ = s.measure(config{apk: "phone.apk", outputDir: t.TempDir(), aapt2: "aapt2"})
	t.Error("measure returned")
}

// TestTheLiveScanDoesNotPairWithTheLinkWhereTheEmulatorEnds is the fall-back that is for a camera that reads nothing: a device that is
// gone is paired with by no link, and none of the checks after it runs.
func TestTheLiveScanDoesNotPairWithTheLinkWhereTheEmulatorEnds(t *testing.T) {
	sc := newScanScene(t)
	dir := t.TempDir()
	d := &fakeDevice{machine: sc.m, logs: []string{"", pairedLogText("10.0.2.2", scanFingerprint), pairedLogText("10.0.2.2", scanFingerprint)}}
	var output strings.Builder
	s := d.session()
	s.log = &output
	made := 0
	s.connect = func(loopbackFile, host string) (computer, error) {
		return computer{
			link: func() (string, error) {
				made++
				return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", made), nil
			},
			code: func() (string, string, error) {
				made++
				return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", made), computerCode, nil
			},
		}, nil
	}
	// The emulator ends when the camera is opened on the picture of the calibration.
	tapped := sc.m.tapped
	var at time.Time
	sc.m.tapped = func(tap string) {
		tapped(tap)
		if tap == photoTap && !d.gone {
			d.gone, at = true, d.clock
		}
	}
	c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: filepath.Join(dir, "link.txt"), loopbackLinkFile: "loopback.txt", linkHost: "10.0.2.2",
		shots: filepath.Join(dir, "shots"), aapt2: "aapt2", checkLiveScan: sc.file, checkPlan: true, checkPalette: true}
	err := s.measure(c)
	if !errors.Is(err, errEmulatorBroke) {
		t.Fatalf("measure = %v, want the error of an emulator that is gone\n%s", err, output.String())
	}
	if got := deepLinkCommands(d); got != 0 {
		t.Errorf("the phone was paired with the link %d times after the emulator ended", got)
	}
	if took := d.clock.Sub(at); took > 15*time.Second {
		t.Errorf("the run went on for %s after the emulator ended", took)
	}
	out := output.String()
	if !strings.Contains(out, "live scan: START") || strings.Contains(out, "plan: START") || strings.Contains(out, "palette: START") ||
		strings.Contains(out, "live scan: the phone is paired with the link instead") {
		t.Errorf("the output goes on after the emulator ended:\n%s", out)
	}
	if !strings.Contains(out, "\nlive scan: FAIL: the emulator no longer answers: ") || !strings.HasPrefix(err.Error(), "live scan: the emulator no longer answers") {
		t.Errorf("the live scan does not end with a FAIL line that says that the emulator no longer answers, or the error does not name it (%v):\n%s", err, out)
	}
	// It is not told as a camera that read nothing: no try is made again on a device that is not there.
	if strings.Contains(out, "paired nothing in 3 tries") || sc.opened != 1 {
		t.Errorf("the camera was opened %d times, want once, and the output has the tries of a camera that read nothing:\n%s", sc.opened, out)
	}
}

// TestGuardedTakesTheAbortOfTheWaitsAndNothingElse is the end of a check that the device ended under, as an error that names the check, and
// a panic of another kind that goes on.
func TestGuardedTakesTheAbortOfTheWaitsAndNothingElse(t *testing.T) {
	d := &fakeDevice{}
	s := d.session()
	lost := fmt.Errorf("%w: the test", errEmulatorBroke)
	err := s.guarded("plan", func() error { panic(abort{lost}) })
	if !errors.Is(err, errEmulatorBroke) || err.Error() != "plan: the emulator no longer answers: the test" {
		t.Errorf("guarded = %v, want the error of the abort, with the name of the check", err)
	}
	if err := s.guarded("plan", func() error { return nil }); err != nil {
		t.Errorf("guarded = %v for a check that passed", err)
	}
	failure := errors.New("the plan failed")
	if err := s.guarded("plan", func() error { return failure }); !errors.Is(err, failure) {
		t.Errorf("guarded = %v for a check that failed, want its error as it was", err)
	}
	defer func() {
		if r := recover(); r != "something else" {
			t.Errorf("guarded ended with %v, want the panic that was not its own", r)
		}
	}()
	_ = s.guarded("plan", func() error { panic("something else") })
	t.Error("guarded returned")
}
