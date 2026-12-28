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

package e2erun

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

// backupScenario is the export of the settings to a file, and the import of that file after things were changed: the file chooser is
// asked for the file (the end-to-end build asks the scenario, which answers), the export holds the portable settings in its
// envelope and nothing that belongs to the computer, the import shows what it would change before it changes it, applying it
// brings the settings back, and undoing it takes them to what they were before it. A file that is no export changes nothing,
// and a chooser that is closed does nothing.
func backupScenario(s *appsession.Session, projects featuresProjects) {
	exported := filepath.Join(s.Sandbox, "exported settings.json")
	editor := s.Stage().Editor() + " --reuse-window"
	s.Navigate(appsession.Settings)
	s.WaitForKey("backup-export-button")

	s.Step("the settings are exported")
	s.PressKey("backup-export-button")
	question := s.AnswerChooser(exported, func(question appsession.Question) string {
		switch {
		case !question.Save:
			return "the export saves a file"
		case !samePath(filepath.Dir(question.Initial), s.Home) || filepath.Base(question.Initial) != "vfox-plus-settings.json":
			return "it starts at vfox-plus-settings.json in the home folder"
		case !slices.Equal(question.Extensions, []string{"json"}):
			return "it offers JSON files"
		}
		return ""
	})
	s.WaitForSnack("Exported to " + exported + ".")
	data, err := os.ReadFile(exported)
	s.Check(err == nil, fmt.Sprintf("the export is written to the file that was chosen (%v): %+v", err, question))
	var file struct {
		App      string         `json:"app"`
		Kind     string         `json:"kind"`
		Version  int            `json:"version"`
		Settings map[string]any `json:"settings"`
	}
	s.Check(json.Unmarshal(data, &file) == nil, "the export is JSON")
	s.Check(file.App == "vfox-plus" && file.Kind == "settings" && file.Version == 1, fmt.Sprintf("the export says what it is: %q %q %d", file.App, file.Kind, file.Version))
	s.Check(file.Settings["editor"] == editor, fmt.Sprintf("the export holds the editor: %v", file.Settings["editor"]))
	s.Check(len(groupsOf(file.Settings)) == 1, fmt.Sprintf("the export holds the group: %v", file.Settings["groups"]))
	for _, key := range []string{"vfoxExecutable", "webRemote", "environments", "sshHosts", "pairedDevices"} {
		_, found := file.Settings[key]
		s.Check(!found, fmt.Sprintf("what belongs to the computer (%s) is not in the export", key))
	}
	s.Check(!strings.Contains(string(data), s.Vfox), "the path of vfox is not in the export")
	if runtime.GOOS != "windows" {
		info, err := os.Stat(exported)
		s.Check(err == nil && info.Mode().Perm() == 0o600, fmt.Sprintf("the export is for its owner only: %v", info.Mode()))
	}

	s.Step("things are changed")
	s.ClickButton("Dark")
	waitForSettings(s, "the dark theme in the settings", func(settings map[string]any) bool { return settings["theme"] == "dark" })
	s.Fill("Editor command", "other-editor", true)
	waitForSettings(s, "the other editor in the settings", func(settings map[string]any) bool { return settings["editor"] == "other-editor" })
	s.Navigate(appsession.Projects)
	s.ClickItem("backend")
	s.WaitForKey("group-delete")
	s.PressDialogKey("group-delete")
	s.WaitForSnack("Deleted group backend.")
	changed := waitForSettings(s, "the group gone from the settings", func(settings map[string]any) bool { return len(groupsOf(settings)) == 0 })
	s.Check(changed["theme"] == "dark" && changed["editor"] == "other-editor", "the changes are in the settings")

	s.Step("a file that is no export changes nothing")
	notExport := filepath.Join(s.Sandbox, "not an export.json")
	s.Check(os.WriteFile(notExport, []byte(`{"app":"another","kind":"settings","version":1,"settings":{"theme":"light"}}`), 0o644) == nil, "the file can be written")
	s.Navigate(appsession.Settings)
	s.PressKey("backup-import-button")
	question = s.AnswerChooser(notExport, func(question appsession.Question) string {
		if question.Save || !slices.Equal(question.Extensions, []string{"json"}) {
			return "the import opens a JSON file"
		}
		return ""
	})
	s.WaitForSnack("This file is not an export of vfox+ settings.")
	s.Check(!appsession.HasKey(s.Tree(), "backup-apply"), "no changes are offered for a file that is no export")

	s.Step("a chooser that is closed does nothing")
	s.PressKey("backup-import-button")
	s.AnswerChooser("", nil)
	s.Settle()
	s.Pause(500 * time.Millisecond)
	s.Check(!appsession.HasKey(s.Tree(), "backup-apply"), "nothing is offered when no file was chosen")

	s.Step("the export is imported: the changes are listed first")
	s.PressKey("backup-import-button")
	s.AnswerChooser(exported, nil)
	s.WaitForText("Import these changes?")
	tree := s.WaitUntilKeys("the three changes of the import (the theme, the editor and the group)", "difference", 3)
	lines := appsession.KeysWith(tree, "difference")
	var said []string
	for _, key := range lines {
		said = append(said, appsession.ValueOf(tree, key))
	}
	// The lines are said as the page of the settings says what they change: its titles and the words of its choices.
	wantGroup := "Groups backend: — → nodejs@22.21.0, " + projects.alpha + ", " + projects.beta
	s.Check(slices.Contains(said, "Theme: Dark → System"), fmt.Sprintf("the import says that the theme goes back: %q", said))
	s.Check(slices.Contains(said, "Editor command: other-editor → "+editor), fmt.Sprintf("the import says that the editor goes back: %q", said))
	s.Check(slices.ContainsFunc(said, func(line string) bool { return samePathLine(line, wantGroup) }), fmt.Sprintf("the import says that the group comes back: %q, not %q", said, wantGroup))
	s.Check(settingsOf(s)["theme"] == "dark", "the settings are not changed before the import is applied")

	s.Step("applying it brings the settings back")
	s.PressKey("backup-apply")
	s.WaitForSnack("Settings imported.")
	restored := waitForSettings(s, "the settings as they were exported", func(settings map[string]any) bool {
		return settings["editor"] == editor && len(groupsOf(settings)) == 1
	})
	s.Check(restored["theme"] == nil || restored["theme"] == "system", fmt.Sprintf("the theme is the one that was exported: %v", restored["theme"]))
	back, _ := groupNamed(restored, "backend")
	s.Check(back.Versions["nodejs"] == "22.21.0" && len(back.Projects) == 2, fmt.Sprintf("the group is back with its versions and its projects: %+v", back))

	s.Step("undoing it takes the settings to what they were before")
	s.ClickSnackAction("Settings imported.", "Undo")
	undone := waitForSettings(s, "the settings as before the import", func(settings map[string]any) bool {
		return settings["editor"] == "other-editor" && len(groupsOf(settings)) == 0
	})
	s.Check(undone["theme"] == "dark", fmt.Sprintf("the theme is dark again: %v", undone["theme"]))
}

// samePathLine tells whether the line says the same as want, whose folders may be written as the system writes them.
func samePathLine(line, want string) bool {
	if line == want {
		return true
	}
	prefix, rest, ok := strings.Cut(want, ", ")
	if !ok || !strings.HasPrefix(line, prefix+", ") {
		return false
	}
	have := strings.Split(strings.TrimPrefix(line, prefix+", "), ", ")
	wanted := strings.Split(rest, ", ")
	return len(have) == len(wanted) && func() bool {
		for i := range have {
			if !samePath(have[i], wanted[i]) {
				return false
			}
		}
		return true
	}()
}
