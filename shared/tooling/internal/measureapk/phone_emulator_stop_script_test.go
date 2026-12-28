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
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests below run shared/scripts/phone-emulator-stop.sh, which stops an emulator that a session of the phone job left
// running, against stand-ins of adb, pgrep and pkill: a file that stands for the emulator says what they find, and the
// stand-ins stop nothing on the machine that the tests run on.

const (
	// stopAdb stands in for adb: it lists an emulator while $FAKES/emulator is there, and takes it away as it is asked to kill
	// it, but where $FAKES/stubborn says that the emulator answers no longer. $FAKES/leaving is an emulator that is on its way
	// out as the script starts, which is gone after the first listing, and $FAKES/noadb an adb that answers nothing.
	stopAdb = `#!/bin/sh
echo "adb $*" >>"$FAKES/calls.log"
if [ -e "$FAKES/noadb" ]; then exit 1; fi
case "$*" in
devices)
  echo "List of devices attached"
  if [ -e "$FAKES/emulator" ]; then printf 'emulator-5554\tdevice\n'; fi
  if [ -e "$FAKES/leaving" ]; then rm -f "$FAKES/emulator"; fi
  ;;
*"emu kill")
  if [ ! -e "$FAKES/stubborn" ]; then rm -f "$FAKES/emulator"; fi
  ;;
esac
`
	// stopPgrep stands in for pgrep: there is a process of an emulator while $FAKES/emulator is there.
	stopPgrep = `#!/bin/sh
echo "pgrep $*" >>"$FAKES/calls.log"
[ -e "$FAKES/emulator" ]
`
	// stopPkill stands in for pkill: it takes the emulator away, but where $FAKES/unkillable says that nothing does.
	stopPkill = `#!/bin/sh
echo "pkill $*" >>"$FAKES/calls.log"
if [ ! -e "$FAKES/unkillable" ]; then rm -f "$FAKES/emulator"; fi
`
)

func TestTheStepThatStopsAnEmulatorThatASessionLeftStopsItAndOnlyIt(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the script runs on the ubuntu runner")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash to run the script with")
	}
	script := readPhoneRepository(t, "shared", "scripts", "phone-emulator-stop.sh")
	for _, test := range []struct {
		name string
		// left are the files of $FAKES that the case starts with: what is left running, and what does not end it.
		left []string
		// failed is whether the script has to say that the emulator is still there, and calls and absent what it has to have
		// asked of the stand-ins and what it must not have.
		failed        bool
		calls, absent []string
		says          string
	}{
		{name: "nothing is left", calls: []string{"adb devices"}, absent: []string{"emu kill", "pkill"}},
		{name: "one that goes on its own was not left", left: []string{"emulator", "leaving"},
			calls: []string{"adb devices"}, absent: []string{"emu kill", "pkill"}},
		{name: "one that is there where adb answers nothing is ended by its process", left: []string{"emulator", "noadb"},
			calls: []string{"pgrep -f qemu-system", "pkill -KILL -f qemu-system"}, says: "::warning::"},
		{name: "nothing is left where adb answers nothing", left: []string{"noadb"},
			calls: []string{"pgrep -f qemu-system"}, absent: []string{"emu kill", "pkill"}},
		{name: "an emulator that answers is asked to end", left: []string{"emulator"},
			calls: []string{"adb -s emulator-5554 emu kill"}, absent: []string{"pkill"}, says: "::warning::"},
		{name: "one that answers no longer is ended by its process", left: []string{"emulator", "stubborn"},
			calls: []string{"adb -s emulator-5554 emu kill", "pkill -KILL -f qemu-system"}, says: "::warning::"},
		{name: "one that nothing ends fails the step", left: []string{"emulator", "stubborn", "unkillable"},
			calls: []string{"pkill -KILL -f qemu-system"}, failed: true, says: "::error::"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			fakes := filepath.Join(root, "fakes")
			files := map[string]string{
				filepath.Join(root, "shared", "scripts", "phone-emulator-stop.sh"): script,
				filepath.Join(root, "sdk", "platform-tools", "adb"):                stopAdb,
				filepath.Join(root, "bin", "pgrep"):                                stopPgrep,
				filepath.Join(root, "bin", "pkill"):                                stopPkill,
			}
			for _, name := range test.left {
				files[filepath.Join(fakes, name)] = ""
			}
			files[filepath.Join(fakes, "calls.log")] = ""
			for path, text := range files {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			command := exec.CommandContext(ctx, bash, "shared/scripts/phone-emulator-stop.sh")
			command.Dir = root
			command.Env = []string{
				"PATH=" + filepath.Join(root, "bin") + string(os.PathListSeparator) + os.Getenv("PATH"),
				"ANDROID_HOME=" + filepath.Join(root, "sdk"),
				"EMULATOR_STOP_GRACE=1",
				"EMULATOR_STOP_WAIT=1",
				"FAKES=" + fakes,
			}
			out, err := command.CombinedOutput()
			if failed := err != nil; failed != test.failed {
				t.Errorf("the script failed: %v, want %v (%v)\n%s", failed, test.failed, err, out)
			}
			log, err := os.ReadFile(filepath.Join(fakes, "calls.log"))
			if err != nil {
				t.Fatal(err)
			}
			calls := strings.Split(strings.TrimSpace(string(log)), "\n")
			for _, want := range test.calls {
				if !slices.Contains(calls, want) {
					t.Errorf("the script did not call %q: %q", want, calls)
				}
			}
			for _, unwanted := range test.absent {
				if slices.ContainsFunc(calls, func(c string) bool { return strings.Contains(c, unwanted) }) {
					t.Errorf("the script called %q, which it must not: %q", unwanted, calls)
				}
			}
			if test.says == "" {
				if strings.TrimSpace(string(out)) != "" {
					t.Errorf("the script says %q where there is nothing to say", out)
				}
			} else if !strings.Contains(string(out), test.says) {
				t.Errorf("the script says %q, want %q in it", out, test.says)
			}
		})
	}
}
