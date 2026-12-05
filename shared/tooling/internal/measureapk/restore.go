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
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// localTransport keeps backups on the device, in the place of the cloud of Google or of a new phone.
const localTransport = "com.android.localtransport/.LocalTransport"

var (
	// pairNeedsLabel is the title of the card of the pairing page that says that the saved computer has to be
	// paired with again.
	pairNeedsLabel = regexp.MustCompile(`^(This phone must pair again|需要重新配对)$`)
	// backupResult is the line of `bmgr backupnow` that says how the backup of a package ended.
	backupResult = regexp.MustCompile(`(?m)^Package (\S+) with result: (.+?)\s*$`)
	// backupSet is a line of `bmgr list sets`, which names the token of a set of backups.
	backupSet = regexp.MustCompile(`(?m)^\s*([0-9a-fA-F]+) : `)
)

// restoredBackupSignsInNowhere is --check-restore. The app is started again, where it has to be paired still, as
// the session that it keeps has to outlive its process. Then the system backs the app up, its data are cleared,
// which takes its keys of the keystore with them, and the backup is restored, as on a new phone that the owner moves
// to. There the app has to ask to pair again: what a backup of the app holds must not sign in. An app that the system
// takes no backup of passes.
func (s *session) restoredBackupSignsInNowhere(c config, pkg, activity string) error {
	component := pkg + "/" + activity
	if err := s.start("am start -S -W -n " + component); err != nil {
		return err
	}
	if err := s.awaitPaired(c, "the app that started again"); err != nil {
		return err
	}
	for _, command := range []string{"bmgr enable true", "bmgr transport " + localTransport} {
		out, err := s.adb("shell", command)
		if err != nil {
			return err
		}
		if strings.Contains(string(out), "Error") {
			return fmt.Errorf("%s: %s", command, strings.TrimSpace(string(out)))
		}
	}
	out, err := s.adb("shell", "bmgr backupnow "+pkg)
	if err != nil {
		return err
	}
	result := ""
	for _, match := range backupResult.FindAllStringSubmatch(string(out), -1) {
		if match[1] == pkg {
			result = match[2]
		}
	}
	switch result {
	case "Success":
	case "Backup is not allowed":
		fmt.Fprintf(s.log, "the system takes no backup of %s\n", pkg)
		return nil
	default:
		return fmt.Errorf("no backup of the app: %s", strings.TrimSpace(string(out)))
	}
	sets, err := s.adb("shell", "bmgr list sets")
	if err != nil {
		return err
	}
	set := backupSet.FindStringSubmatch(string(sets))
	if set == nil {
		return fmt.Errorf("no set of backups to restore: %s", strings.TrimSpace(string(sets)))
	}
	cleared, err := s.adb("shell", "pm clear "+pkg)
	if err != nil {
		return err
	}
	if !strings.Contains(string(cleared), "Success") {
		return fmt.Errorf("pm clear: %s", strings.TrimSpace(string(cleared)))
	}
	restored, err := s.adb("shell", "bmgr restore "+set[1]+" "+pkg)
	if err != nil {
		return err
	}
	if !strings.Contains(string(restored), "restoreFinished: 0") {
		return fmt.Errorf("no restore of the backup: %s", strings.TrimSpace(string(restored)))
	}
	if err := s.start("am start -S -W -n " + component); err != nil {
		return err
	}
	shot, shown := s.awaitScreen(tabTimeout, func(shot screen) bool { return hasTabBar(shot) || hasLabel(shot.elements, pairNeedsLabel) })
	switch {
	case shown && hasTabBar(shot):
		s.keepDump(c.shots, "restore", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, "restore.png"))
		return fmt.Errorf("the app restored from its backup is paired: the backup of the app holds what signs the phone in")
	case !shown:
		// Without the saved computer the restore brought back nothing, and the check says nothing.
		s.keepDump(c.shots, "restore", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, "restore.png"))
		return fmt.Errorf("the app restored from its backup does not ask to pair again within %s: the screen has %s", tabTimeout, labelsOf(shot.elements))
	}
	fmt.Fprintln(s.log, "the app restored from its backup asks to pair again")
	return nil
}

// awaitPaired waits until the app, what it is called in the errors, shows its tabs, and still shows them once it has
// settled: a computer that no longer accepts its session sends it to the pairing page.
func (s *session) awaitPaired(c config, what string) error {
	shot, shown := s.awaitScreen(tabTimeout, func(shot screen) bool { return hasTabBar(shot) || hasLabel(shot.elements, pairNeedsLabel) })
	if shown && hasTabBar(shot) {
		s.sleep(c.settle)
		var err error
		if shot, err = s.dump(); err != nil {
			return err
		}
		if hasTabBar(shot) {
			return nil
		}
	}
	s.keepDump(c.shots, "restart", shot)
	return fmt.Errorf("%s is not paired: the screen has %s", what, labelsOf(shot.elements))
}
