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
// and the weight of the text (--check-back-after-recreation): it is for an emulator, which CI makes for the run. It takes
// the one emulator that adb lists, and any other device only where --device names it; every command of adb then names
// the device (-s), so that a device that is attached while the run goes on is not the one that it acts on. What it
// switches of the system is read before the first change and put back at the end, also when the run fails half way.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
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

// onRestore notes how to put back something of the device that the run is about to change.
func (s *session) onRestore(undo func() error) { s.undos = append(s.undos, undo) }

// putBack puts back what the run changed of the device, the last change first, and says what could not be.
func (s *session) putBack() error {
	var errs []error
	for len(s.undos) > 0 {
		undo := s.undos[len(s.undos)-1]
		s.undos = s.undos[:len(s.undos)-1]
		if err := undo(); err != nil {
			errs = append(errs, fmt.Errorf("putting the device back as it was: %w", err))
		}
	}
	return errors.Join(errs...)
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
		s.onRestore(func() error { return s.shellEach(command) })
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
	s.onRestore(func() error {
		_, err := s.adb("shell", "cmd", "uimode", "night", was[1])
		return err
	})
}
