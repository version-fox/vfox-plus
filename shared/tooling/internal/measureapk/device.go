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

// The device that a run acts on, and what the run changes of it. A run installs the app over the one that is there,
// clears its data (--check-restore), turns the WiFi off (--mobile-network), changes the theme of the system (--pictures)
// and the weight of the text (--check-back-after-recreation), and turns backups on (--check-restore); it grants the
// camera to the app and writes pictures over the file that the emulator reads as its camera (--check-live-scan), has the
// computer that it is paired with add a plugin and take it away (--check-plan), and switches the language of the screens
// of the app, a setting of the app that it puts back (--check-palette): it is for an
// emulator, which CI makes for the run. It takes the one emulator that adb lists, and any other device only where
// --device names it; every command of adb then names the device (-s), so that a device that is attached while the run
// goes on is not the one that it acts on. What it switches of the system is read before the first change and put back at
// the end, also when the run fails half way or is interrupted. A device that adb reaches over the network keeps its WiFi
// (see reachedOverNetwork).

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

// attached is a device as `adb devices` lists it: its serial, and its state, which is "device" where it is ready.
type attached struct{ serial, state string }

// listDevices reads what `adb devices` prints.
func listDevices(text string) []attached {
	var devices []attached
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		devices = append(devices, attached{serial: fields[0], state: fields[1]})
	}
	return devices
}

// isEmulator reports whether the ready device is an emulator: its serial is one that adb gives an emulator, or the kernel
// of the device is that of the emulator (ro.kernel.qemu), as for an emulator that is reached by its address.
func isEmulator(adb func(serial string, args ...string) ([]byte, error), serial string) bool {
	if strings.HasPrefix(serial, "emulator-") {
		return true
	}
	out, err := adb(serial, "shell", "getprop", "ro.kernel.qemu")
	return err == nil && strings.TrimSpace(string(out)) == "1"
}

// chooseDevice is the serial of the device that the run acts on: the one that named says, which has to be ready, or
// else the one emulator that adb lists. A device that is not an emulator is never taken unless it is named: the run
// would install the app on a person's phone, clear its data and turn its WiFi off. adb runs adb, on the device of the
// serial, or with no device for "".
func chooseDevice(adb func(serial string, args ...string) ([]byte, error), named string) (string, error) {
	out, err := adb("", "devices")
	if err != nil {
		return "", err
	}
	devices := listDevices(string(out))
	var listed []string
	for _, d := range devices {
		listed = append(listed, d.serial+" ("+d.state+")")
	}
	if named != "" {
		for _, d := range devices {
			if d.serial != named {
				continue
			}
			if d.state != "device" {
				return "", fmt.Errorf("the device %s that --device names is not ready: adb lists it as %s", named, d.state)
			}
			return named, nil
		}
		return "", fmt.Errorf("the device %s that --device names is not attached: adb lists %s", named, orNone(listed))
	}
	var emulators, others []string
	for _, d := range devices {
		switch {
		case d.state != "device":
			others = append(others, d.serial+" ("+d.state+")")
		case isEmulator(adb, d.serial):
			emulators = append(emulators, d.serial)
		default:
			others = append(others, d.serial)
		}
	}
	switch {
	case len(emulators) == 1:
		return emulators[0], nil
	case len(emulators) > 1:
		return "", fmt.Errorf("several emulators are attached (%s): name the one to use with --device", strings.Join(emulators, ", "))
	case len(others) == 0:
		return "", errors.New("no device is attached: start an emulator, or attach a device and name it with --device")
	default:
		return "", fmt.Errorf("no emulator is attached, and the devices that are (%s) are used only where --device names them: "+
			"the run installs the app over the one there, can clear its data, and turns off the WiFi of the device and changes its theme for a while",
			strings.Join(others, ", "))
	}
}

func orNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}

// reachedOverNetwork reports whether adb reaches the device of the serial over the network, through its WiFi: by an
// address (adb connect HOST:PORT), or by the name that wireless debugging announces (_adb-tls-connect) or that
// adb tcpip does (_adb). Turning the WiFi of such a device off ends the connection of adb with it, and with it the run and
// the putting back of the WiFi.
func reachedOverNetwork(serial string) bool {
	if strings.Contains(serial, "._adb-tls-connect._tcp") || strings.Contains(serial, "._adb._tcp") {
		return true
	}
	_, port, err := net.SplitHostPort(serial)
	if err != nil {
		return false
	}
	_, err = strconv.ParseUint(port, 10, 16)
	return err == nil
}

// change is how one thing that the run changed of the device is put back: the command of adb that does, and what it has to
// say, where it can end well and do nothing.
type change struct {
	args []string
	want string
}

// onRestore notes how to put back something of the device that the run is about to change, and returns what puts it back
// before the end of the run, once.
func (s *session) onRestore(c change) (restore func() error) {
	restore, _ = s.restorable(func() (*change, error) { return &c, nil })
	return restore
}

// restorable makes a change of the device whose putting back depends on what it said, and notes how to put it back, as one
// thing: a run that is interrupted meanwhile waits for it, and puts it back too. act gives no change where it left nothing
// to put back. restore puts it back before the end of the run, once.
func (s *session) restorable(act func() (*change, error)) (restore func() error, err error) {
	s.restoring.Lock()
	defer s.restoring.Unlock()
	noted, err := act()
	if noted == nil {
		return func() error { return nil }, err
	}
	s.changes = append(s.changes, noted)
	return func() error {
		s.restoring.Lock()
		defer s.restoring.Unlock()
		i := slices.Index(s.changes, noted)
		if i < 0 {
			return nil
		}
		s.changes = slices.Delete(s.changes, i, i+1)
		return s.undo(noted)
	}, err
}

// putBack puts back what the run changed of the device, the last change first, and says what could not be. It may be called
// more than once, and at the same time: a second call waits until the first is done.
func (s *session) putBack() error {
	s.restoring.Lock()
	defer s.restoring.Unlock()
	var errs []error
	for len(s.changes) > 0 {
		last := s.changes[len(s.changes)-1]
		s.changes = s.changes[:len(s.changes)-1]
		if err := s.undo(last); err != nil {
			errs = append(errs, fmt.Errorf("putting the device back as it was: %w", err))
		}
	}
	return errors.Join(errs...)
}

// undo runs the command of a change, which stop does not hold back. Nothing is put back on a device that is gone: what the run changed
// of it went with it, and a command on it would wait to be told so.
func (s *session) undo(c *change) error {
	if s.gone() != nil {
		return nil
	}
	adb := s.adb
	if s.direct != nil {
		adb = s.direct
	}
	out, err := adb(c.args...)
	if err != nil {
		return err
	}
	if c.want != "" && !strings.Contains(string(out), c.want) {
		return fmt.Errorf("%s: %s", strings.Join(c.args, " "), strings.TrimSpace(string(out)))
	}
	return nil
}

// errStopped is what a command of a run is once the run is interrupted.
var errStopped = errors.New("the run is interrupted: nothing more is run on the device")

// hold has the commands of the run go through a gate that stop closes: one command at a time, and none once it is closed.
// What puts the device back goes past it.
func (s *session) hold() {
	direct := s.adb
	s.direct = direct
	s.adb = func(args ...string) ([]byte, error) {
		s.held.Lock()
		defer s.held.Unlock()
		if s.stopped.Load() {
			return nil, errStopped
		}
		return direct(args...)
	}
}

// stop is what an interrupted run does while the run goes on: no command of the run starts any more, it waits for the
// one that runs, and puts the device back as it was. The flag comes before the lock, which a run that goes on from one
// command to the next could take again before stop does.
func (s *session) stop() error {
	s.stopped.Store(true)
	// The lock is let go before the putting back, which waits for a change that the run is making (restorable): the run
	// may ask for the lock while it makes it.
	s.waitForCommand()
	return s.putBack()
}

// waitForCommand waits until the command of the run that is on the device has ended.
func (s *session) waitForCommand() {
	s.held.Lock()
	defer s.held.Unlock()
}

// run is measure as the command runs it: a SIGINT or a SIGTERM that interrupts it puts back what it changed of the device
// before the process ends, with the status of the signal.
func (s *session) run(c config) error {
	s.hold()
	return interrupt.Guard("measure-apk", func(steps *interrupt.Cleanups) error {
		// Noted before anything is changed: a run that is already being cleaned up changes nothing.
		if err := steps.Add(func() {
			if err := s.stop(); err != nil {
				fmt.Fprintln(s.log, err)
			}
		}); err != nil {
			return err
		}
		return s.measure(c)
	})
}

// readSetting is a value of the settings of the device, as `settings get` prints it ("null" for none).
func (s *session) readSetting(namespace, key string) (string, error) {
	out, err := s.adb("shell", "settings", "get", namespace, key)
	return strings.TrimSpace(string(out)), err
}

// rememberNetworks notes whether the WiFi and the mobile data are on, which --mobile-network switches, so that they are
// put back as they were at the end of the run. A state that cannot be read is said, and left as the run leaves it.
func (s *session) rememberNetworks() {
	for _, network := range []struct{ key, command string }{{"wifi_on", "svc wifi"}, {"mobile_data", "svc data"}} {
		was, err := s.readSetting("global", network.key)
		if err != nil || (was != "0" && was != "1") {
			fmt.Fprintf(s.log, "warning: whether %q is on cannot be read (%q, %v), so it is not put back\n", network.key, was, err)
			continue
		}
		command := network.command + " enable"
		if was == "0" {
			command = network.command + " disable"
		}
		s.onRestore(change{args: []string{"shell", command}})
	}
}

// nightMode is what `cmd uimode night` says of the theme of the system, as it takes it back.
var nightMode = regexp.MustCompile(`Night mode: (yes|no|auto|custom_schedule|custom_bedtime)\b`)

// rememberTheme notes the theme of the system before the run changes it the first time, so that it is put back at the
// end of the run: the pictures end in the light theme, and a phone that was in the dark one stayed light.
func (s *session) rememberTheme() {
	if s.themeNoted {
		return
	}
	s.themeNoted = true
	out, err := s.adb("shell", "cmd", "uimode", "night")
	was := nightMode.FindStringSubmatch(string(out))
	if err != nil || was == nil {
		fmt.Fprintf(s.log, "warning: the theme of the system cannot be read (%q, %v), so it is not put back\n", strings.TrimSpace(string(out)), err)
		return
	}
	s.onRestore(change{args: []string{"shell", "cmd", "uimode", "night", was[1]}})
}
