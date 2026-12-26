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

// An emulator of CI sometimes ends under the run (its process dies of a signal while it draws a screen, and adb then says "device
// 'emulator-5554' not found"). Every wait of the tool that reads the screen takes such an answer for a screen that is not there yet,
// and waits its minute and a half for it, one wait after another, and the reads of the log of the device at the end of a run ask a
// device that is not there to answer, two minutes each: in the last run the tool ended six minutes after the emulator crashed.
//
// A device that is gone is told as soon as a command fails the way that a missing device does: the tool asks adb where the device is,
// and runs a command on it, twice, two seconds apart (watch). If it is not there both times, the run is over: every command that
// follows fails with errEmulatorBroke at once, and the next wait, which is where the tool would wait for a screen, leaves the whole
// run (the waits panic with abort, which measure recovers, so that no wait has to be written to know of it).

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// errEmulatorBroke is the error of a run whose device is gone. Its words are what shared/scripts/phone-flows.sh and phone-broken.sh
// look for in the log of the run to run it again on a new emulator, so they are not to be changed alone.
var errEmulatorBroke = errors.New("the emulator no longer answers")

var (
	// probeTimeout is how long each of the two commands that look at a device that may be gone may take, and logcatTimeout how long
	// the log of the device may take to read, which is a copy of a buffer that the device keeps and no work. A device that adb lists
	// and that runs nothing is found by two looks of probeTimeout with goneLookPause between them: in 10 seconds. They are variables
	// so that a test need not wait, and none of them is longer than adbTimeout.
	probeTimeout  = 4 * time.Second
	logcatTimeout = 20 * time.Second
)

const (
	// goneLooks is how many times in a row the device has to be found gone, goneLookPause apart, for it to be: a device whose adb
	// connection drops for a moment, as one does while Android starts again, is back by the second look.
	goneLooks     = 2
	goneLookPause = 2 * time.Second
)

// lostMessage is what adb says of a command that it could not run on the device because it is not there, is offline, or its
// connection closed.
var lostMessage = regexp.MustCompile(`(?i)device (?:'[^']*' )?not found|device offline|no devices/emulators found|error: closed|waiting for device|protocol fault`)

// lostLike says whether the error of a command is the kind that a device that is gone gives: one that did not answer in time, or one
// that adb words as a missing device. It says nothing for a command that the device ran and that failed, as most of them do.
func lostLike(err error) bool {
	return errors.Is(err, errNoAnswer) || lostMessage.MatchString(err.Error())
}

// commandTimeout is how long a command of adb may take: adbTimeout, or less for the commands that look at a device that may be gone and
// for the one that reads its log.
func commandTimeout(args []string) time.Duration {
	switch {
	case len(args) > 0 && args[0] == "get-state", len(args) == 2 && args[0] == "shell" && args[1] == "true":
		return min(probeTimeout, adbTimeout)
	case len(args) > 0 && args[0] == "logcat":
		return min(logcatTimeout, adbTimeout)
	}
	return adbTimeout
}

// abort is what the waits of the run panic with once the device is gone, to leave every wait at once. measure recovers it.
type abort struct{ err error }

// gone is the error of the device that the run found gone, nil while it is not.
func (s *session) gone() error {
	if lost := s.lost.Load(); lost != nil {
		return *lost
	}
	return nil
}

// lose notes that the device is gone, and says so in the log once.
func (s *session) lose(err error) error {
	if s.lost.CompareAndSwap(nil, &err) {
		fmt.Fprintln(s.log, err)
	}
	return s.gone()
}

// watch has the commands and the waits of the run know of a device that is gone: a command that fails like one on a missing device is
// followed by the look at the device (lookAtDevice), the commands after the device was found gone fail with errEmulatorBroke without
// being run, and the next wait panics with abort. It is called once, before the first command.
func (s *session) watch() {
	adb, sleep := s.adb, s.sleep
	s.adb = func(args ...string) ([]byte, error) {
		if err := s.gone(); err != nil {
			return nil, err
		}
		out, err := adb(args...)
		if err == nil || errors.Is(err, errStopped) || !lostLike(err) {
			return out, err
		}
		if why, lost := lookAtDeviceTwice(adb, sleep); lost {
			return out, s.lose(fmt.Errorf("%w: %s (found out by: %v)", errEmulatorBroke, why, err))
		}
		return out, err
	}
	s.sleep = func(wait time.Duration) {
		// The waits that cleaning up after the abort runs go through are not waited for.
		if err := s.gone(); err != nil {
			if s.unwinding.CompareAndSwap(false, true) {
				panic(abort{err})
			}
			return
		}
		sleep(wait)
	}
}

// guarded runs a check of the flows, and gives the abort of its waits back as an error that names the check, so that a check that the
// device ended under says how it ended with its FAIL line, as any check that fails does, and the run that goes on to the next check
// or ends does so on the error and not on a panic.
func (s *session) guarded(name string, check func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			ended, ok := r.(abort)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("%s: %w", name, ended.err)
		}
	}()
	return check()
}

// lookAtDeviceTwice says why the device is gone if it is found so twice, goneLookPause apart, and that it is not if it answers once.
func lookAtDeviceTwice(adb func(args ...string) ([]byte, error), sleep func(time.Duration)) (why string, gone bool) {
	for look := 0; look < goneLooks; look++ {
		if look > 0 {
			sleep(goneLookPause)
		}
		if why = lookAtDevice(adb); why == "" {
			return "", false
		}
	}
	return why, true
}

// lookAtDevice says what is wrong with the device, and "" if it is not gone: adb knows it and it runs a command. A device that adb
// knows and whose command does not end in time is gone as much as one that adb does not know.
func lookAtDevice(adb func(args ...string) ([]byte, error)) string {
	state, err := adb("get-state")
	switch got := strings.TrimSpace(string(state)); {
	case err != nil:
		return strings.TrimSpace(err.Error())
	case got != "device":
		return fmt.Sprintf("adb get-state says %q", got)
	}
	if _, err := adb("shell", "true"); err != nil {
		return "adb knows the device and it runs no command: " + strings.TrimSpace(err.Error())
	}
	return ""
}
