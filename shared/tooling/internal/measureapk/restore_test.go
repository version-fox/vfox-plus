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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pairAgainScreen is the pairing page of an app whose saved computer has to be paired with again.
const pairAgainScreen = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy rotation="0">
  <node index="0" text="This phone must pair again" class="android.view.View" clickable="false" bounds="[60,400][1020,480]" />
  <node index="1" text="Last computer" class="android.view.View" clickable="false" bounds="[60,900][1020,980]" />
  <node index="2" text="Connect" class="android.widget.Button" clickable="true" bounds="[60,1100][1020,1220]" />
</hierarchy>
`

// firstScreen is the pairing page of an app that has never paired.
const firstScreen = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy rotation="0">
  <node index="0" text="Pairing link" class="android.widget.EditText" clickable="true" bounds="[60,900][1020,1080]" />
</hierarchy>
`

// The commands of bmgr that turn backups on to the local transport and leave them as they were, and what bmgr says to
// each on a device whose backups were off and went to the cloud of Google.
const (
	backupsEnabled = "shell bmgr enabled 2>&1"
	enableBackups  = "shell bmgr enable true 2>&1"
	selectLocal    = "shell bmgr transport com.android.localtransport/.LocalTransport 2>&1"
	wipeBackup     = "shell bmgr wipe com.android.localtransport/.LocalTransport dev.vfox.vfoxplus 2>&1"
	selectCloud    = "shell bmgr transport com.google.android.gms/.backup.BackupTransportService 2>&1"
	disableBackups = "shell bmgr enable false 2>&1"
)

var bmgrAnswers = map[string]string{
	backupsEnabled: "Backup Manager currently disabled\n",
	enableBackups:  "Backup Manager now enabled\n",
	selectLocal: "Selected transport com.android.localtransport/.LocalTransport " +
		"(formerly com.google.android.gms/.backup.BackupTransportService)\n",
	wipeBackup: "Wiped backup data for dev.vfox.vfoxplus on com.android.localtransport/.LocalTransport\n",
	selectCloud: "Selected transport com.google.android.gms/.backup.BackupTransportService " +
		"(formerly com.android.localtransport/.LocalTransport)\n",
	disableBackups: "Backup Manager now disabled\n",
}

// backupDevice is a fake device whose app the system backs up and restores: before are the screens until the
// restore, after that which the restored app shows, and answers what bmgr says in place of success.
type backupDevice struct {
	fakeDevice
	after   string
	answers map[string]string
}

func (d *backupDevice) run(t *testing.T) ([]string, error) {
	t.Helper()
	s := d.session()
	s.adb = func(args ...string) ([]byte, error) {
		command := strings.Join(args, " ")
		answer, ok := bmgrAnswers[command]
		if !ok {
			answer, ok = map[string]string{
				"shell bmgr backupnow dev.vfox.vfoxplus": "Running non-incremental backup for 1 requested packages.\n" +
					"Package @pm@ with result: Success\nPackage dev.vfox.vfoxplus with result: Success\nBackup finished with result: Success\n",
				"shell bmgr list sets":                   "  1 : Local disk image\n",
				"shell pm clear dev.vfox.vfoxplus":       "Success\n",
				"shell bmgr restore 1 dev.vfox.vfoxplus": "restoreStarting: 1 packages\nonUpdate: 0 = dev.vfox.vfoxplus\nrestoreFinished: 0\ndone\n",
			}[command]
		}
		if !ok {
			return d.adb(args...)
		}
		d.commands = append(d.commands, command)
		if said, ok := d.answers[command]; ok {
			answer = said
		}
		if strings.HasPrefix(command, "shell bmgr restore ") {
			d.screens, d.screenIndex = []string{d.after}, 0
		}
		return []byte(answer), nil
	}
	err := s.restoredBackupSignsInNowhere(config{shots: t.TempDir()}, "dev.vfox.vfoxplus", "dev.mygo.MyGoActivity")
	var asked []string
	for _, command := range d.commands {
		if strings.HasPrefix(command, "shell am start") || strings.HasPrefix(command, "shell bmgr") || strings.HasPrefix(command, "shell pm clear") {
			asked = append(asked, command)
		}
	}
	return asked, err
}

func TestTheRestoredBackupOfTheAppAsksToPairAgain(t *testing.T) {
	d := &backupDevice{fakeDevice: fakeDevice{screens: []string{tabsScreen}}, after: pairAgainScreen}
	asked, err := d.run(t)
	if err != nil {
		t.Fatal(err)
	}
	start := "shell am start -S -W -n dev.vfox.vfoxplus/dev.mygo.MyGoActivity"
	// The backup is wiped, and backups are left as they were.
	want := []string{start, backupsEnabled, enableBackups, selectLocal,
		"shell bmgr backupnow dev.vfox.vfoxplus", "shell bmgr list sets", "shell pm clear dev.vfox.vfoxplus",
		"shell bmgr restore 1 dev.vfox.vfoxplus", start, wipeBackup, selectCloud, disableBackups}
	if !slices.Equal(asked, want) {
		t.Errorf("the device was asked for %q, want %q", asked, want)
	}
}

func TestTheRestoredBackupOfTheAppMustNotSignIn(t *testing.T) {
	for name, test := range map[string]struct {
		before, after string
		answers       map[string]string
		want          string
	}{
		"paired":          {tabsScreen, tabsScreen, nil, "the backup of the app holds what signs the phone in"},
		"nothing back":    {tabsScreen, firstScreen, nil, "does not ask to pair again"},
		"lost on restart": {pairAgainScreen, pairAgainScreen, nil, "the app that started again is not paired"},
		"no backup": {tabsScreen, pairAgainScreen, map[string]string{
			"shell bmgr backupnow dev.vfox.vfoxplus": "Package dev.vfox.vfoxplus with result: Transport error\n"}, "no backup of the app"},
		"no set":      {tabsScreen, pairAgainScreen, map[string]string{"shell bmgr list sets": "\n"}, "no set of backups"},
		"not cleared": {tabsScreen, pairAgainScreen, map[string]string{"shell pm clear dev.vfox.vfoxplus": "Failed\n"}, "pm clear: Failed"},
		"no restore": {tabsScreen, pairAgainScreen, map[string]string{
			"shell bmgr restore 1 dev.vfox.vfoxplus": "restoreFinished: -1000\n"}, "no restore of the backup"},
		"no transport": {tabsScreen, pairAgainScreen, map[string]string{
			selectLocal: "Unknown transport 'com.android.localtransport/.LocalTransport' specified; no changes made.\n"}, "Unknown transport"},
		"not enabled": {tabsScreen, pairAgainScreen, map[string]string{
			enableBackups: "Error: Could not access the Backup Manager.  Is the system running?\n"}, "Could not access the Backup Manager"},
		"not wiped": {tabsScreen, pairAgainScreen, map[string]string{wipeBackup: "\n"}, "bmgr wipe"},
	} {
		t.Run(name, func(t *testing.T) {
			d := &backupDevice{fakeDevice: fakeDevice{screens: []string{test.before}}, after: test.after, answers: test.answers}
			asked, err := d.run(t)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("err = %v, want one with %q", err, test.want)
			}
			// Once backups were turned on, they are left as they were, whatever fails after.
			if slices.Contains(asked, enableBackups) != slices.Contains(asked, disableBackups) && test.answers[enableBackups] == "" {
				t.Errorf("backups were not left as they were: %q", asked)
			}
			if slices.Contains(asked, "shell bmgr backupnow dev.vfox.vfoxplus") && !slices.Contains(asked, wipeBackup) {
				t.Errorf("the backup was not wiped: %q", asked)
			}
		})
	}
}

// TestAScreenThatUiautomatorCannotDumpIsNotTheOneBefore: uiautomator ends well where it dumps nothing, and the file
// of the dump before, such as that of the app before its data were cleared, stays on the device.
func TestAScreenThatUiautomatorCannotDumpIsNotTheOneBefore(t *testing.T) {
	d := &backupDevice{fakeDevice: fakeDevice{screens: []string{tabsScreen}}, after: pairAgainScreen}
	restored, failures := false, 3
	s := d.session()
	var file string
	s.adb = func(args ...string) ([]byte, error) {
		command := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(command, "shell uiautomator dump "):
			if restored && failures > 0 {
				failures--
				return []byte("ERROR: null root node returned by UiTestAutomationBridge.\n"), nil
			}
			text, err := d.adb("shell", "cat "+screenFile)
			file = string(text)
			return []byte("UI hierchary dumped to: " + screenFile + "\n"), err
		case command == "shell cat "+screenFile:
			return []byte(file), nil
		case strings.HasPrefix(command, "shell bmgr "), strings.HasPrefix(command, "shell pm clear "):
			if answer, ok := bmgrAnswers[command]; ok {
				return []byte(answer), nil
			}
			if strings.HasPrefix(command, "shell bmgr restore ") {
				restored, d.screens, d.screenIndex = true, []string{d.after}, 0
				return []byte("restoreFinished: 0\n"), nil
			}
			return []byte(map[string]string{
				"shell bmgr backupnow dev.vfox.vfoxplus": "Package dev.vfox.vfoxplus with result: Success\n",
				"shell bmgr list sets":                   "  1 : Local disk image\n",
				"shell pm clear dev.vfox.vfoxplus":       "Success\n",
			}[command]), nil
		}
		return d.adb(args...)
	}
	if err := s.restoredBackupSignsInNowhere(config{shots: t.TempDir()}, "dev.vfox.vfoxplus", "dev.mygo.MyGoActivity"); err != nil {
		t.Fatal(err)
	}
	if failures != 0 {
		t.Errorf("%d dumps that fail were not asked for", failures)
	}
}

// TestAScreenThatUiautomatorCannotDumpOnceFailsNothing: where uiautomator now and then dumps no screen, as an
// emulator of CI did, the checks read the screen again, those that read it once too.
func TestAScreenThatUiautomatorCannotDumpOnceFailsNothing(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(link, []byte("https://10.0.2.2:8443/auth/connect/tok123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &fakeDevice{machine: inputMachine("80011"), logs: []string{"", pairedLogText("10.0.2.2", "AA:BB"), pairedLogText("10.0.2.2", "AA:BB")}}
	var output strings.Builder
	s := d.session()
	s.log = &output
	dumps := 0
	s.adb = func(args ...string) ([]byte, error) {
		if strings.HasPrefix(strings.Join(args, " "), "shell uiautomator dump ") {
			if dumps++; dumps%2 == 1 {
				return []byte("ERROR: null root node returned by UiTestAutomationBridge.\n"), nil
			}
		}
		return d.adb(args...)
	}
	c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: link, shots: filepath.Join(dir, "shots"), aapt2: "aapt2",
		checkBack: true, checkInputType: true}
	if err := s.measure(c); err != nil {
		t.Fatalf("measure = %v\n%s", err, output.String())
	}
}

func TestAnAppThatTheSystemTakesNoBackupOfPasses(t *testing.T) {
	d := &backupDevice{fakeDevice: fakeDevice{screens: []string{tabsScreen}}, answers: map[string]string{
		"shell bmgr backupnow dev.vfox.vfoxplus": "Package dev.vfox.vfoxplus with result: Backup is not allowed\nBackup finished with result: Success\n"}}
	asked, err := d.run(t)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(asked, "shell pm clear dev.vfox.vfoxplus") {
		t.Errorf("the data of an app without a backup were cleared: %q", asked)
	}
}

func TestTheRestoreCheckNeedsAPairing(t *testing.T) {
	err := Run([]string{"--apk", "phone.apk", "--output", "out", "--check-restore"})
	if err == nil || !strings.Contains(err.Error(), "--check-restore needs --pair-link-file") {
		t.Errorf("err = %v", err)
	}
}
