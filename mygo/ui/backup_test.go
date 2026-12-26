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

package ui

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// exportWith is the file of an export of the default settings, changed by change.
func exportWith(t *testing.T, change func(s *settings.AppSettings)) []byte {
	t.Helper()
	exported := settings.DefaultSettings()
	change(&exported)
	data, err := settings.Export(exported)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// An import is applied to the settings as they are when the person presses Apply, and not as they were when the dialog opened:
// what another device changed meanwhile, which the file says nothing of, stays, and the Undo gives back the settings that the
// import found, that change in them.
func TestAnImportIsAppliedToTheSettingsAsTheyAreWhenItIsApplied(t *testing.T) {
	ta := defaultApp(t)
	data := exportWith(t, func(s *settings.AppSettings) { s.Editor = "code" })
	ta.app.previewImport(data)
	ta.settle()
	ta.mustText("Import these changes?")
	// A host of SSH that another device adds while the dialog is open: a file of an export holds none.
	host := settings.SSHHost{ID: "ssh:one", Name: "build", Destination: "ci@build.example.com"}
	ta.updateSettings(func(s *settings.AppSettings) { s.SSHHosts = append(s.SSHHosts, host) })
	ta.button("Apply")
	ta.mustText("Settings imported.")
	now := ta.app.workspace.Settings.Settings()
	if now.Editor != "code" {
		t.Errorf("the import was not applied: the editor is %q", now.Editor)
	}
	if len(now.SSHHosts) != 1 || now.SSHHosts[0] != host {
		t.Errorf("the host that was added while the dialog was open is gone: %+v", now.SSHHosts)
	}
	ta.button("Undo")
	now = ta.app.workspace.Settings.Settings()
	if now.Editor != "" {
		t.Errorf("Undo did not take the import back: the editor is %q", now.Editor)
	}
	if len(now.SSHHosts) != 1 || now.SSHHosts[0] != host {
		t.Errorf("Undo took away the host that was added before the import: %+v", now.SSHHosts)
	}
}

// Settings that cannot be saved are used all the same, and a person who imports them is told that they were imported, with the
// button that takes them back, and then that they were not saved: the import is no less theirs for the disk being full.
func TestAnImportThatCannotBeSavedIsSaidToBeAppliedAndCanBeTakenBack(t *testing.T) {
	ta, _ := refusingApp(t, windowHeight)
	data := exportWith(t, func(s *settings.AppSettings) { s.Editor = "code" })
	ta.app.previewImport(data)
	ta.settle()
	ta.button("Apply")
	ta.mustText("Settings imported.")
	ta.mustText(notSaved)
	if got := ta.app.workspace.Settings.Settings().Editor; got != "code" {
		t.Errorf("the settings in use do not have the import: the editor is %q", got)
	}
	ta.button("Undo")
	if got := ta.app.workspace.Settings.Settings().Editor; got != "" {
		t.Errorf("Undo did not take the import back: the editor is %q", got)
	}
}

// What the file says is so already where another device imported it while the dialog was open: nothing changes, and no button
// is offered to take back what was not done.
func TestAnImportThatAnotherDeviceMadeMeanwhileChangesNothing(t *testing.T) {
	ta := defaultApp(t)
	data := exportWith(t, func(s *settings.AppSettings) { s.Editor = "code" })
	ta.app.previewImport(data)
	ta.settle()
	ta.updateSettings(func(s *settings.AppSettings) { s.Editor = "code" })
	ta.button("Apply")
	ta.mustText("Nothing changes.")
	if ta.text("Settings imported.") {
		t.Errorf("an import that changes nothing is said to have been applied: %q", ta.texts())
	}
	if _, ok := ta.find(kit.RoleButton, "Undo"); ok {
		t.Error("an import that changes nothing offers to be undone")
	}
}

// The preview of an import says what it changes in the words of the page of the settings, and a value as that page shows it: not
// the name that the file gives a setting, a colour in the hexadecimal of an ARGB, or "true" and "false".
func TestThePreviewOfAnImportSaysWhatItChangesAsThePageOfTheSettingsDoes(t *testing.T) {
	before := settings.DefaultSettings()
	before.Theme, before.Motion, before.Language = settings.ThemeSystem, settings.MotionSystem, settings.LanguageSystem
	before.UseSystemColor, before.SeedColor = true, 0xFF6750A4
	before.RailExpanded, before.OverviewList, before.Lightweight = false, false, false
	before.Editor, before.UpdateMirror = "", ""
	after := before
	after.Theme, after.Motion, after.Language = settings.ThemeDark, settings.MotionReduced, settings.LanguageSimplifiedChinese
	after.UseSystemColor, after.SeedColor = false, 0xFF7E57C2
	after.RailExpanded, after.OverviewList, after.Lightweight = true, true, true
	after.Editor, after.UpdateMirror = "code", "https://gh-proxy.org/"
	differences := settings.Differences(before, after)
	// The lists and the maps of the file say what they add, and the groups what they hold.
	differences = append(differences,
		settings.Difference{Field: "searches", Subject: "java", Now: "tem"},
		settings.Difference{Field: "extraEnvironment", Subject: "FOO", Now: "bar"},
		settings.Difference{Field: "projects", Subject: "/work/app"},
		settings.Difference{Field: "ignoredFindings", Subject: "plugin-update"},
		settings.Difference{Field: "groups", Subject: "web", Now: "nodejs@24"},
		settings.Difference{Field: "groups", Subject: "api", Was: "maven@3.9.16", Now: "maven@3.9.15"},
	)
	if len(differences) != 16 {
		t.Fatalf("the test lists %d changes of the file, and expects 16: %+v", len(differences), differences)
	}
	ta := defaultApp(t)
	for _, c := range []struct {
		language settings.LanguagePreference
		want     []string
	}{
		{settings.LanguageEnglish, []string{
			"Theme: System → Dark",
			"Use the desktop accent color: On → Off",
			"Color: #6750A4 → #7E57C2",
			"Animation: System → Reduced",
			"Language: System → 简体中文",
			"Show labels: Off → On",
			"Overview: Map → List",
			"Lightweight mode: Off → On",
			"Editor command: — → code",
			"Update mirror: — → https://gh-proxy.org/",
			"Searches java: — → tem",
			"Environment variables FOO: — → bar",
			"Projects: + /work/app",
			"Ignored findings: + plugin-update",
			"Groups web: — → nodejs@24",
			"Groups api: maven@3.9.16 → maven@3.9.15",
		}},
		{settings.LanguageSimplifiedChinese, []string{
			"主题：跟随系统 → 深色",
			"使用桌面强调色：开 → 关",
			"颜色：#6750A4 → #7E57C2",
			"动画：跟随系统 → 减弱",
			"语言：跟随系统 → 简体中文",
			"显示标签：关 → 开",
			"总览：地图 → 列表",
			"轻量模式：关 → 开",
			"编辑器命令：— → code",
			"更新镜像：— → https://gh-proxy.org/",
			"搜索 java：— → tem",
			"环境变量 FOO：— → bar",
			"项目：+ /work/app",
			"已忽略的发现：+ plugin-update",
			"分组 web：— → nodejs@24",
			"分组 api：maven@3.9.16 → maven@3.9.15",
		}},
	} {
		ta.updateSettings(func(s *settings.AppSettings) { s.Language = c.language })
		ta.frame()
		for i, d := range differences {
			got := ta.app.differenceText(d)
			if got != c.want[i] {
				t.Errorf("%s, %s: the line is %q, want %q", c.language, d.Field, got, c.want[i])
			}
			// The names of the file are camel case, which no word of the page is.
			if strings.Contains(got, d.Field) {
				t.Errorf("%s: the line %q says the name that the file gives it, %q", c.language, got, d.Field)
			}
			for _, raw := range []string{"true", "false", "ff7e57c2", "ff6750a4"} {
				if strings.Contains(got, raw) {
					t.Errorf("%s: the line %q says a value as the file holds it: %q", c.language, got, raw)
				}
			}
		}
	}
}

// The dialog of the preview shows those lines, and none of them says a name of the file.
func TestTheDialogOfThePreviewOfAnImportShowsTheLinesInTheWordsOfThePage(t *testing.T) {
	ta := defaultApp(t)
	data := exportWith(t, func(s *settings.AppSettings) {
		s.Theme, s.UseSystemColor, s.SeedColor, s.RailExpanded = settings.ThemeDark, false, 0xFF7E57C2, true
	})
	ta.app.previewImport(data)
	ta.settle()
	ta.mustText("Theme: System → Dark")
	ta.mustText("Show labels: Off → On")
	if color := ta.mustTextWith("Color: "); !strings.HasSuffix(color, " → #7E57C2") {
		t.Errorf("the colour is not said as the pickers say it: %q", color)
	}
	for _, text := range ta.texts() {
		for _, raw := range []string{"seedColor", "useSystemColor", "railExpanded", "true", "false"} {
			if strings.Contains(text, raw) {
				t.Errorf("the preview says %q as the file does: %q", raw, text)
			}
		}
	}
}

// The export is written whole over a file that was there, which a person may pick again as the last export: a file that is longer
// leaves nothing of itself behind, no file that was written to first is left in the folder, and the mode is that of its owner: a
// new file is for its owner only, and one that was there keeps the mode that its owner gave it.
func TestTheExportOfTheSettingsReplacesTheFileWholeAndKeepsItsMode(t *testing.T) {
	ta := defaultApp(t)
	folder := t.TempDir()
	want, err := settings.Export(ta.app.workspace.Settings.Settings())
	if err != nil {
		t.Fatal(err)
	}
	exported := func(path string) {
		t.Helper()
		ta.desktop.choose(path)
		ta.app.exportSettings()
		ta.until("the export", func() bool {
			got, err := os.ReadFile(path) //nolint:gosec // The test names the file itself.
			return err == nil && bytes.Equal(got, want)
		})
		ta.settle()
		ta.mustTextWith("Exported to ")
	}

	// The last export, which is longer than this one and is no export, as a file that is picked again may be.
	last := filepath.Join(folder, "last.json")
	if err := os.WriteFile(last, bytes.Repeat([]byte("x"), 1<<16), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(last, 0o640); err != nil { //nolint:gosec // The mode that the export must keep.
		t.Fatal(err)
	}
	// A reader that has the file open as it is exported still reads all that it held: the new content is made beside the file and
	// replaces it, where a write that truncates the file first would cut what the reader has to read. (Windows does not replace a
	// file that is open, which is why the writer tries again there.)
	var reader *os.File
	if runtime.GOOS != "windows" {
		if reader, err = os.Open(last); err != nil { //nolint:gosec // The test made the file.
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = reader.Close() })
	}
	exported(last)
	if reader != nil {
		if held, err := io.ReadAll(reader); err != nil || len(held) != 1<<16 {
			t.Errorf("a reader of the file reads %d bytes (%v) after the export, and the file held %d", len(held), err, 1<<16)
		}
	}
	if runtime.GOOS != "windows" {
		expectMode(t, last, 0o640, "the file that was there has the mode %v, and keeps the one it had")
	}

	fresh := filepath.Join(folder, "fresh.json")
	exported(fresh)
	if runtime.GOOS != "windows" {
		expectMode(t, fresh, 0o600, "a new file has the mode %v, and is for its owner only")
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("the folder holds %q, and a file that was written to first is no export", names)
	}
}

// expectMode reports to t a file at path whose permissions are not want, with report, which says the mode that it has; and a file that
// cannot be looked at is reported as one, for there is no mode of it to say.
func expectMode(t interface {
	Helper()
	Errorf(format string, args ...any)
}, path string, want fs.FileMode, report string) {
	t.Helper()
	info, err := os.Stat(path)
	switch {
	case err != nil:
		t.Errorf("%s cannot be looked at: %v", path, err)
	case info.Mode().Perm() != want:
		t.Errorf(report, info.Mode().Perm())
	}
}

// reports are what a check reported.
type reports []string

func (r *reports) Helper()                           {}
func (r *reports) Errorf(format string, args ...any) { *r = append(*r, fmt.Sprintf(format, args...)) }

// The check of the mode of an export reports a file that is not there and does not fall over it, so that the reason why it is not
// there is what the test that failed says.
func TestTheCheckOfTheModeOfAFileReportsOneThatIsNotThere(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone.json")
	var said reports
	expectMode(&said, gone, 0o600, "the file has the mode %v")
	if len(said) != 1 || !strings.Contains(said[0], "cannot be looked at") || !strings.Contains(said[0], gone) {
		t.Errorf("the file that is not there is said as %q", said)
	}
}

// A file that cannot be written says so, and the file that was there is as it was: the export goes to a new file, which replaces it
// only once it holds everything.
func TestAnExportThatCannotBeWrittenSaysSoAndLeavesTheFileAsItWas(t *testing.T) {
	ta := defaultApp(t)
	folder := t.TempDir()
	last := filepath.Join(folder, "last.json")
	if err := os.WriteFile(last, []byte("what the file held"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The folder of the file is not there, which the writer makes none of.
	ta.desktop.choose(filepath.Join(folder, "missing", "export.json"))
	ta.app.exportSettings()
	ta.until("what is said", func() bool { _, ok := ta.textWith("The file failed: "); return ok })
	if got, err := os.ReadFile(last); err != nil || string(got) != "what the file held" { //nolint:gosec // The test made the file.
		t.Errorf("the file that was there is %q (%v)", got, err)
	}
}
