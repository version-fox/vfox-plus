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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The test program as a run of measure-apk that is interrupted: it writes each command that it runs on its device to the
// file of interruptedRecordEnv, and, at the command that begins as interruptedAtEnv says, it says that it is there and
// takes a moment, in the command or, with interruptedInSleepEnv, in the next wait after it.
const (
	interruptedRecordEnv  = "MEASUREAPK_INTERRUPTED_RECORD"
	interruptedAtEnv      = "MEASUREAPK_INTERRUPTED_AT"
	interruptedInSleepEnv = "MEASUREAPK_INTERRUPTED_IN_SLEEP"
)

// interruptionTakes is how long the run waits where it is to be interrupted.
const interruptionTakes = 2 * time.Second

func TestHelperInterruptedMeasure(t *testing.T) {
	record := os.Getenv(interruptedRecordEnv)
	if record == "" {
		t.Skip("the run of the other test")
	}
	log, err := os.OpenFile(record, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(link, []byte("https://10.0.2.2:8443/auth/connect/tok123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &fakeDevice{machine: guideMachine(), night: "yes",
		settings: map[string]string{"global wifi_on": "1", "global mobile_data": "0", "secure font_weight_adjustment": "100"},
		logs:     []string{"", pairedLogText("10.0.2.2", "AA:BB"), pairedLogText("10.0.2.2", "AA:BB")}}
	s := d.session()
	s.log = os.Stdout
	at, inSleep := os.Getenv(interruptedAtEnv), os.Getenv(interruptedInSleepEnv) != ""
	there := false
	interrupted := func() {
		_, _ = log.WriteString("interrupt now\n")
		time.Sleep(interruptionTakes)
	}
	fake := s.adb
	s.adb = func(args ...string) ([]byte, error) {
		command := strings.Join(args, " ")
		_, _ = log.WriteString(command + "\n")
		if answer, ok := bmgrAnswers[command]; ok {
			return []byte(answer), nil
		}
		answers := map[string]string{
			"shell bmgr backupnow dev.vfox.vfoxplus": "Package dev.vfox.vfoxplus with result: Success\n",
			"shell bmgr list sets":                   "  1 : Local disk image\n",
		}
		if answer, ok := answers[command]; ok {
			if command == "shell bmgr backupnow dev.vfox.vfoxplus" && strings.HasPrefix(command, at) {
				interrupted()
			}
			return []byte(answer), nil
		}
		out, err := fake(args...)
		if !there && strings.HasPrefix(command, at) {
			there = true
			if !inSleep {
				interrupted()
			}
		}
		return out, err
	}
	sleep := s.sleep
	s.sleep = func(wait time.Duration) {
		sleep(wait)
		if there && inSleep {
			inSleep = false
			interrupted()
		}
	}
	c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: link, shots: filepath.Join(dir, "shots"), aapt2: "aapt2",
		mobileNetwork: true, checkRecreation: true, checkRestore: true}
	if err := s.run(c); err != nil {
		t.Fatalf("the run was not interrupted: %v", err)
	}
	t.Fatal("the run was not interrupted")
}

// An interrupt that comes while the run makes a change whose putting back depends on what the change says waits for it,
// and puts it back too, and neither waits for the other forever.
func TestAnInterruptWhileAChangeIsMadeWaitsForItAndPutsItBack(t *testing.T) {
	var ran []string
	s := &session{log: io.Discard, adb: func(args ...string) ([]byte, error) {
		ran = append(ran, strings.Join(args, " "))
		return []byte("done"), nil
	}}
	s.hold()
	making, ended := make(chan struct{}), make(chan error, 1)
	go func() {
		<-making
		ended <- s.stop()
	}()
	go func() {
		_, _ = s.restorable(func() (*change, error) {
			_, err := s.adb("shell", "make")
			close(making)
			// Time for stop to come to wait for the change, and then another command of the run, which it holds back.
			time.Sleep(200 * time.Millisecond)
			_, _ = s.adb("shell", "more")
			return &change{args: []string{"shell", "undo"}}, err
		})
	}()
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("stop = %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("stop waits for the change, and the change waits for stop")
	}
	if want := []string{"shell make", "shell undo"}; !slices.Equal(ran, want) {
		t.Errorf("the device was asked for %q, want %q", ran, want)
	}
}

// A run that is interrupted, by a Ctrl-C, puts back what it changed of the device, runs nothing more on it, and ends as
// the signal ends a process.
func TestAnInterruptedRunPutsTheDeviceBackAndEndsAsTheSignalEndsAProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGINT to send to a process")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		at      string
		inSleep bool
		// want is what puts the device back, in its order.
		want []string
	}{
		"in a command, with the mobile network and the bold text": {
			at: "shell settings put secure font_weight_adjustment 300",
			want: []string{"shell settings put secure font_weight_adjustment 100", "shell svc data disable",
				"shell svc wifi enable"},
		},
		"in a wait, with the mobile network": {
			at: "shell svc wifi disable", inSleep: true,
			want: []string{"shell svc data disable", "shell svc wifi enable"},
		},
		// The weight of the text, which the device has at 100, was not read yet: nothing of it is changed.
		"in the command before the weight of the text is read": {
			at:   "shell dumpsys window",
			want: []string{"shell svc data disable", "shell svc wifi enable"},
		},
		"with the backups on the local transport": {
			at:   "shell bmgr backupnow ",
			want: []string{wipeBackup, selectCloud, disableBackups, "shell svc data disable", "shell svc wifi enable"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			record := filepath.Join(t.TempDir(), "record")
			run := exec.Command(self, "-test.run=^TestHelperInterruptedMeasure$") //nolint:gosec // The test program.
			run.Env = append(os.Environ(), interruptedRecordEnv+"="+record, interruptedAtEnv+"="+test.at)
			if test.inSleep {
				run.Env = append(run.Env, interruptedInSleepEnv+"=1")
			}
			var output strings.Builder
			run.Stdout, run.Stderr = &output, &output
			if err := run.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = run.Process.Kill() }()
			recorded := func() []string {
				content, _ := os.ReadFile(record)
				return strings.Split(strings.TrimSpace(string(content)), "\n")
			}
			for deadline := time.Now().Add(time.Minute); !slices.Contains(recorded(), "interrupt now"); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(deadline) {
					_ = run.Process.Kill()
					_ = run.Wait()
					t.Fatalf("the run never came to %q: %s", test.at, output.String())
				}
			}
			if err := run.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
			err := run.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 130 {
				t.Errorf("the run ended with %v, want the status 130; it said:\n%s", err, output.String())
			}
			commands := recorded()
			after := commands[slices.Index(commands, "interrupt now")+1:]
			// Nothing but the putting back runs once the run is interrupted.
			if !slices.Equal(after, test.want) {
				t.Errorf("after the interrupt the device was asked for %q, want %q; the run said:\n%s", after, test.want, output.String())
			}
		})
	}
}
