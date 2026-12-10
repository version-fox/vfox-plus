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
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// adbOfDevices is adb on a machine that has the devices that list says (as `adb devices` prints them), whose kernel is
// that of the emulator where qemu says so. It keeps the commands, with the serial that each named.
func adbOfDevices(list string, qemu map[string]bool, commands *[]string) func(serial string, args ...string) ([]byte, error) {
	return func(serial string, args ...string) ([]byte, error) {
		command := strings.TrimSpace(serial + " " + strings.Join(args, " "))
		*commands = append(*commands, command)
		switch {
		case serial == "" && strings.Join(args, " ") == "devices":
			return []byte("List of devices attached\n" + list + "\n"), nil
		case serial != "" && strings.Join(args, " ") == "shell getprop ro.kernel.qemu":
			if qemu[serial] {
				return []byte("1\n"), nil
			}
			return []byte("\n"), nil
		}
		return nil, errors.New("the machine has no answer to " + command)
	}
}

// The run acts on an emulator: it installs the app over the one that is there, clears its data and turns its WiFi off. adb
// chose the device before, which was the only one attached, a phone with wireless debugging among them; now the run takes
// the one emulator that adb lists, and any other device only where --device names it.
func TestTheRunTakesAnEmulatorAndAnotherDeviceOnlyWhereItIsNamed(t *testing.T) {
	for _, c := range []struct {
		name  string
		list  string
		qemu  map[string]bool
		named string
		want  string // The serial, or what the error says.
		fails bool
	}{
		{"the emulator of CI", "emulator-5554\tdevice", nil, "", "emulator-5554", false},
		{"a phone on its cable", "R58M123ABC\tdevice", nil, "", "the devices that are (R58M123ABC) are used only where --device names them", true},
		{"a phone with wireless debugging", "192.168.1.5:5555\tdevice", nil, "", "used only where --device names them", true},
		{"a phone of the pairing of wireless debugging", "adb-R58M123ABC-x1y2z3._adb-tls-connect._tcp\tdevice", nil, "", "used only where --device names them", true},
		{"an emulator that is reached by its address", "127.0.0.1:5555\tdevice", map[string]bool{"127.0.0.1:5555": true}, "", "127.0.0.1:5555", false},
		{"a phone beside the emulator", "R58M123ABC\tdevice\nemulator-5554\tdevice", nil, "", "emulator-5554", false},
		{"two emulators", "emulator-5554\tdevice\nemulator-5556\tdevice", nil, "", "several emulators are attached (emulator-5554, emulator-5556)", true},
		{"nothing", "", nil, "", "no device is attached", true},
		{"an emulator that is not ready", "emulator-5554\toffline", nil, "", "emulator-5554 (offline)", true},
		{"a phone that is named", "R58M123ABC\tdevice\nemulator-5554\tdevice", nil, "R58M123ABC", "R58M123ABC", false},
		{"an emulator that is named among two", "emulator-5554\tdevice\nemulator-5556\tdevice", nil, "emulator-5556", "emulator-5556", false},
		{"a device that is named and is not there", "emulator-5554\tdevice", nil, "R58M123ABC", "R58M123ABC that --device names is not attached: adb lists emulator-5554 (device)", true},
		{"a device that is named and does not let adb in", "R58M123ABC\tunauthorized", nil, "R58M123ABC", "is not ready: adb lists it as unauthorized", true},
	} {
		var commands []string
		got, err := chooseDevice(adbOfDevices(c.list, c.qemu, &commands), c.named)
		switch {
		case c.fails && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: %q, %v; want an error that says %q", c.name, got, err, c.want)
		case !c.fails && (err != nil || got != c.want):
			t.Errorf("%s: %q, %v; want %s", c.name, got, err, c.want)
		}
		// Choosing asks what the devices are, and changes nothing of any.
		for _, command := range commands {
			if command != "devices" && !strings.HasSuffix(command, " shell getprop ro.kernel.qemu") {
				t.Errorf("%s: choosing the device ran %q", c.name, command)
			}
		}
	}
	if _, err := chooseDevice(func(string, ...string) ([]byte, error) { return nil, errors.New("adb: command not found") }, ""); err == nil {
		t.Error("a machine without adb has a device")
	}
}

func TestTheDevicesAreReadAsAdbListsThem(t *testing.T) {
	text := "* daemon not running; starting now at tcp:5037\n* daemon started successfully\nList of devices attached\n" +
		"emulator-5554\tdevice\nR58M123ABC\tunauthorized\n0123456789\tno permissions (missing udev rules? user is in the plugdev group); see [http://developer.android.com/tools/device.html]\n\n"
	want := []attached{{"emulator-5554", "device"}, {"R58M123ABC", "unauthorized"}, {"0123456789", "no"}}
	if got := listDevices(text); !slices.Equal(got, want) {
		t.Errorf("listDevices = %v, want %v", got, want)
	}
}

// networkRun is a paired session with --mobile-network on a device whose WiFi and mobile data are as settings say, whose
// pairing fails where failPairing is set, as a run that fails half way.
func networkRun(t *testing.T, settings map[string]string, failPairing bool) (*fakeDevice, error) {
	t.Helper()
	dir := t.TempDir()
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(link, []byte("https://10.0.2.2:8443/auth/connect/tok123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &fakeDevice{
		screens:  []string{confirmScreen, tabsScreen},
		logs:     []string{"", pairedLogText("10.0.2.2", "AA:BB"), pairedLogText("10.0.2.2", "AA:BB")},
		settings: settings,
	}
	s := d.session()
	if failPairing {
		adb := s.adb
		s.adb = func(args ...string) ([]byte, error) {
			if strings.HasPrefix(strings.Join(args, " "), "shell am start -W -a android.intent.action.VIEW") {
				return nil, errors.New("adb shell: exit status 255: error: closed")
			}
			return adb(args...)
		}
	}
	c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: link, shots: filepath.Join(dir, "shots"), aapt2: "aapt2", mobileNetwork: true}
	return d, s.measure(c)
}

// --mobile-network turns the WiFi off for the paired session, and nothing turned it on again where the device kept to its
// mobile network, neither at the end of the run nor where it failed: a phone was left without its WiFi. The WiFi and the
// mobile data are now put back as they were, after a run that passes and after one that fails half way.
func TestTheRunPutsTheWiFiAndTheMobileDataBackAsTheyWere(t *testing.T) {
	for _, failing := range []bool{false, true} {
		for _, before := range []map[string]string{
			{"global wifi_on": "1", "global mobile_data": "0"},
			{"global wifi_on": "1", "global mobile_data": "1"},
			{"global wifi_on": "0", "global mobile_data": "1"},
		} {
			settings := maps.Clone(before)
			d, err := networkRun(t, settings, failing)
			if failing != (err != nil) {
				t.Fatalf("failing %t: %v", failing, err)
			}
			if !slices.Contains(d.commands, "shell svc wifi disable") {
				t.Errorf("failing %t, %v: the paired session did not turn the WiFi off: %q", failing, before, d.commands)
			}
			if !maps.Equal(settings, before) {
				t.Errorf("failing %t: the device was %v before the run and is %v after it", failing, before, settings)
			}
		}
	}
}

// A device that does not say whether its WiFi is on is not put back by a guess: the run says so.
func TestTheRunSaysWhatItCannotPutBack(t *testing.T) {
	d, err := networkRun(t, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(d.commands, "shell svc wifi enable") {
		t.Errorf("a WiFi whose state was not read was turned on: %q", d.commands)
	}
}

// The pictures take the dark ones in the dark theme of the system, and turned the light theme on at the end of each,
// whatever the theme was before: a phone that was in the dark one ended in the light one. The theme is put back as it was.
func TestTheRunPutsTheThemeOfTheSystemBackAsItWas(t *testing.T) {
	for _, before := range []string{"yes", "no", "auto", "custom_schedule"} {
		dir := t.TempDir()
		link := filepath.Join(dir, "link.txt")
		if err := os.WriteFile(link, []byte("https://10.0.2.2:8443/auth/connect/tok123\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		d := &fakeDevice{machine: guideMachine(), night: before, logs: []string{"", pairedLogText("10.0.2.2", "AA:BB"), pairedLogText("10.0.2.2", "AA:BB")}}
		c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: link, shots: filepath.Join(dir, "shots"), pictures: filepath.Join(dir, "pictures"), aapt2: "aapt2"}
		if err := d.session().measure(c); err != nil {
			t.Fatalf("%s: %v", before, err)
		}
		if !slices.Contains(d.commands, "shell cmd uimode night yes") {
			t.Errorf("%s: the dark pictures were not taken in the dark theme: %q", before, d.commands)
		}
		if d.night != before {
			t.Errorf("the theme of the system was %q before the run and is %q after it", before, d.night)
		}
	}
}

// The check of the activity that Android makes again turns the bold text of the accessibility on, and turned it off at
// the end, to no weight at all, whatever it was. It is put back as it was.
func TestTheRunPutsTheWeightOfTheTextBackAsItWas(t *testing.T) {
	for _, before := range []string{"0", "100", "null"} {
		dir := t.TempDir()
		link := filepath.Join(dir, "link.txt")
		if err := os.WriteFile(link, []byte("https://10.0.2.2:8443/auth/connect/tok123\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		settings := map[string]string{"secure font_weight_adjustment": before}
		d := &fakeDevice{machine: guideMachine(), settings: settings, logs: []string{"", pairedLogText("10.0.2.2", "AA:BB"), pairedLogText("10.0.2.2", "AA:BB")}}
		c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: link, shots: filepath.Join(dir, "shots"), aapt2: "aapt2", checkRecreation: true}
		if err := d.session().measure(c); err != nil {
			t.Fatalf("%s: %v", before, err)
		}
		// A weight that was never set is no weight added.
		want := before
		if before == "null" {
			want = "0"
		}
		if got := settings["secure font_weight_adjustment"]; got != want {
			t.Errorf("the weight of the text was %q before the run and is %q after it, want %q", before, got, want)
		}
	}
}

// What cannot be put back fails the run, after what was done, and says so; the rest is put back all the same.
func TestWhatCannotBePutBackIsSaid(t *testing.T) {
	var order []string
	s := &session{log: os.Stderr, adb: func(args ...string) ([]byte, error) {
		order = append(order, args[0])
		switch args[0] {
		case "second":
			return nil, errors.New("the device has gone")
		case "fourth":
			return []byte("it did nothing"), nil
		}
		return []byte("done"), nil
	}}
	s.onRestore(change{args: []string{"first"}})
	s.onRestore(change{args: []string{"second"}})
	s.onRestore(change{args: []string{"third"}, want: "done"})
	s.onRestore(change{args: []string{"fourth"}, want: "done"})
	early := s.onRestore(change{args: []string{"early"}})
	// A change that is put back before the end of the run is put back once.
	if err := early(); err != nil {
		t.Errorf("early = %v", err)
	}
	if err := early(); err != nil {
		t.Errorf("early, again = %v", err)
	}
	err := s.putBack()
	if err == nil || !strings.Contains(err.Error(), "putting the device back as it was: the device has gone") ||
		!strings.Contains(err.Error(), "putting the device back as it was: fourth: it did nothing") {
		t.Errorf("putBack = %v", err)
	}
	if !slices.Equal(order, []string{"early", "fourth", "third", "second", "first"}) {
		t.Errorf("put back in the order %v, want the last change first, and each once", order)
	}
	if err := s.putBack(); err != nil || len(order) != 5 {
		t.Errorf("what was put back is put back again: %v, %v", err, order)
	}
}

// A phone that adb reaches over the network is not taken off its WiFi: that ends the connection of adb, and the run could
// not turn it on again.
func TestTheWiFiOfADeviceReachedOverTheNetworkStaysOn(t *testing.T) {
	for _, serial := range []string{
		"192.168.1.5:5555", "[fd00::1]:37099", "pixel.local:5555", "127.0.0.1:5555",
		"adb-R58M123ABC-x1y2z3._adb-tls-connect._tcp", "adb-R58M123ABC-x1y2z3._adb-tls-connect._tcp.", "adb-R58M123ABC._adb._tcp",
	} {
		dir := t.TempDir()
		link := filepath.Join(dir, "link.txt")
		if err := os.WriteFile(link, []byte("https://10.0.2.2:8443/auth/connect/tok123\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		settings := map[string]string{"global wifi_on": "1", "global mobile_data": "0"}
		d := &fakeDevice{screens: []string{confirmScreen, tabsScreen}, settings: settings,
			logs: []string{"", pairedLogText("10.0.2.2", "AA:BB"), pairedLogText("10.0.2.2", "AA:BB")}}
		s := d.session()
		s.serial = serial
		var said strings.Builder
		s.log = &said
		c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: link, shots: filepath.Join(dir, "shots"), aapt2: "aapt2", mobileNetwork: true}
		if err := s.measure(c); err != nil {
			t.Fatalf("%s: %v", serial, err)
		}
		for _, command := range d.commands {
			if strings.HasPrefix(command, "shell svc ") {
				t.Errorf("%s: the run switched a network of the device: %q", serial, command)
			}
		}
		if !strings.Contains(said.String(), "adb reaches "+serial+" over the network") || !strings.Contains(said.String(), "the WiFi stays") {
			t.Errorf("%s: the run did not say why the WiFi stays: %q", serial, said.String())
		}
		if settings["global wifi_on"] != "1" || settings["global mobile_data"] != "0" {
			t.Errorf("%s: the device is %v after the run", serial, settings)
		}
	}
	// An emulator, and a phone on its cable, have no network between them and adb that the WiFi carries.
	for _, serial := range []string{"emulator-5554", "R58M123ABC", "0123456789ABCDEF", ""} {
		if reachedOverNetwork(serial) {
			t.Errorf("%q is said to be reached over the network", serial)
		}
	}
}

// The wireless debugging of a phone is on its WiFi: turning that off ended adb's connection, so that every command after
// it failed, the one that turns the WiFi on again too, and the phone was left without its WiFi.
func TestAWirelessPhoneKeepsAnAdbThatCanPutItBack(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(link, []byte("https://192.168.1.20:8443/auth/connect/tok123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := map[string]string{"global wifi_on": "1", "global mobile_data": "1"}
	d := &fakeDevice{screens: []string{confirmScreen, tabsScreen}, settings: settings,
		logs: []string{"", pairedLogText("192.168.1.20", "AA:BB"), pairedLogText("192.168.1.20", "AA:BB")}}
	s := d.session()
	s.serial = "192.168.1.50:5555"
	adb, cut := s.adb, false
	s.adb = func(args ...string) ([]byte, error) {
		if cut {
			return nil, errors.New("adb: device '192.168.1.50:5555' not found")
		}
		out, err := adb(args...)
		if strings.Join(args, " ") == "shell svc wifi disable" {
			cut = true
		}
		return out, err
	}
	c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: link, shots: filepath.Join(dir, "shots"), aapt2: "aapt2", mobileNetwork: true}
	if err := s.measure(c); err != nil {
		t.Errorf("measure = %v", err)
	}
	if settings["global wifi_on"] != "1" {
		t.Errorf("the phone is left with its WiFi %q", settings["global wifi_on"])
	}
}
