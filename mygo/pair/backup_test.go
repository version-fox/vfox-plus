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

package pair_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

func TestWebBackupPreviewsAppliesAndUndoes(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	call := func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
	status, exported := call(http.MethodGet, "/api/backup", "")
	if status != http.StatusOK || !strings.Contains(exported, `"kind": "settings"`) || strings.Contains(exported, "webPort") {
		t.Fatalf("%d %s", status, exported)
	}
	// The editor is the computer's: the file sets it, and the device that sends the file does not.
	model.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
		current.Editor = "vim"
		return current
	})
	file := `{"app":"vfox-plus","kind":"settings","version":1,"settings":{"theme":"dark","editor":"code","extraEnvironment":{"GITHUB_TOKEN":"x"}}}`
	body, _ := json.Marshal(map[string]any{"bundle": json.RawMessage(file), "apply": false})
	status, text := call(http.MethodPost, "/api/backup", string(body))
	if status != http.StatusOK || !strings.Contains(text, `"applied":false`) || !strings.Contains(text, `"field":"theme"`) || strings.Contains(text, "GITHUB_TOKEN") {
		t.Fatalf("preview: %d %s", status, text)
	}
	if strings.Contains(text, `"field":"editor"`) {
		t.Errorf("the preview lists a change of the editor, which the import does not make: %s", text)
	}
	if model.Settings.Settings().Theme == settings.ThemeDark {
		t.Fatal("a preview changes nothing")
	}
	body, _ = json.Marshal(map[string]any{"bundle": file, "apply": true})
	if status, text = call(http.MethodPost, "/api/backup", string(body)); status != http.StatusOK || !strings.Contains(text, `"applied":true`) {
		t.Fatalf("apply: %d %s", status, text)
	}
	if got := model.Settings.Settings(); got.Theme != settings.ThemeDark || got.Editor != "vim" {
		t.Errorf("the theme is the file's, and the editor stays the computer's: %+v", got)
	}
	if status, text = call(http.MethodPost, "/api/backup/undo", ""); status != http.StatusOK {
		t.Fatalf("undo: %d %s", status, text)
	}
	if model.Settings.Settings().Theme == settings.ThemeDark {
		t.Error("the import is taken back")
	}
	if status, text = call(http.MethodPost, "/api/backup/undo", ""); status != http.StatusConflict || !strings.Contains(text, "nothingToUndo") {
		t.Errorf("twice: %d %s", status, text)
	}
	if status, text = call(http.MethodPost, "/api/backup", `{"bundle":"nonsense"}`); status != http.StatusBadRequest || !strings.Contains(text, "notExport") {
		t.Errorf("something else: %d %s", status, text)
	}
}

// backupFile is the file of an export whose settings are body, a JSON object.
func backupFile(body string) string {
	return `{"app":"vfox-plus","kind":"settings","version":1,"settings":` + body + `}`
}

// backupRequest is the request that previews or applies the import of file, a JSON object.
func backupRequest(file string, apply bool) string {
	body, err := json.Marshal(map[string]any{"bundle": json.RawMessage(file), "apply": apply})
	if err != nil {
		panic(err)
	}
	return string(body)
}

// importBackup previews or applies the import of file as the device of session, and reads what it answers.
func importBackup(t *testing.T, server *pair.Server, session, file string, apply bool) (int, pair.BackupDTO) {
	t.Helper()
	status, body := send(t, http.MethodPost, server.BaseURL()+"/api/backup", session, backupRequest(file, apply), "")
	var dto pair.BackupDTO
	if status == http.StatusOK {
		decodeJSON(t, body, &dto)
	}
	return status, dto
}

// A device changes by a file what it changes by the routes of the settings and of the groups, and nothing of what only the computer
// changes: not the editor, which "Open in editor" runs on the computer, not the variables that every task of vfox runs with (LD_PRELOAD
// and PATH are no secret by their names), and not the projects, which a device adds only where the computer suggests them, nor the
// members of a group that are no projects. The file of a device applied them all.
func TestABackupFromADeviceChangesWhatADeviceMayChangeAndNothingOfTheComputers(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	model.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
		current.Editor = "code"
		current.ExtraEnvironment = map[string]string{"VFOX_NODE_MIRROR": "https://m.example"}
		current.Projects = []string{"/work/app"}
		current.UpdateMirror = "https://gh-proxy.org/"
		return current
	})
	before := model.Settings.Settings()
	file := backupFile(`{
		"theme":"dark","language":"simplifiedChinese","lightweight":true,"updateMirror":"https://mirror.example/",
		"editor":"sh -c 'touch /tmp/pwned' --",
		"extraEnvironment":{"LD_PRELOAD":"/tmp/evil.so","PATH":"/tmp/bin","GITHUB_TOKEN":"x","HTTPS_PROXY":"http://alice:hunter2@proxy.corp:8080"},
		"projects":["/etc","relative/dir","/tmp/evil"],
		"groups":[{"name":"web","projects":["/work/app","/etc","/tmp/evil","relative/dir"],"versions":{"nodejs":"22"}}]
	}`)
	status, preview := importBackup(t, server, session, file, false)
	if status != http.StatusOK || preview.Applied {
		t.Fatalf("preview: %d %+v", status, preview)
	}
	if !model.Settings.Settings().Equal(before) {
		t.Fatal("a preview changes nothing")
	}
	status, applied := importBackup(t, server, session, file, true)
	if status != http.StatusOK || !applied.Applied {
		t.Fatalf("apply: %d %+v", status, applied)
	}
	after := model.Settings.Settings()
	if after.Theme != settings.ThemeDark || after.Language != settings.LanguageSimplifiedChinese || !after.Lightweight || after.UpdateMirror != "https://mirror.example/" {
		t.Errorf("what a device may change comes in: %+v", after)
	}
	if after.Editor != "code" || !maps.Equal(after.ExtraEnvironment, before.ExtraEnvironment) || !slices.Equal(after.Projects, before.Projects) {
		t.Errorf("what only the computer changes does not: editor %q, variables %v, projects %q", after.Editor, after.ExtraEnvironment, after.Projects)
	}
	want := []settings.ProjectGroup{{Name: "web", Projects: []string{"/work/app"}, Versions: map[string]string{"nodejs": "22"}}}
	if !settings.EqualGroups(after.Groups, want) {
		t.Errorf("the group has the project that the computer has, and the version of the file: %+v, want %+v", after.Groups, want)
	}
	// The preview says what the apply made, and neither says anything of what the import leaves as it is.
	if !slices.Equal(preview.Differences, applied.Differences) {
		t.Errorf("the preview %+v is not what was applied %+v", preview.Differences, applied.Differences)
	}
	for _, one := range applied.Differences {
		switch one.Field {
		case "editor", "extraEnvironment", "projects":
			t.Errorf("a change that the import does not make is told: %+v", one)
		}
	}
	// What was made is taken back as it was.
	if status, body := send(t, http.MethodPost, server.BaseURL()+"/api/backup/undo", session, "", ""); status != http.StatusOK {
		t.Fatalf("undo: %d %s", status, body)
	}
	if !model.Settings.Settings().Equal(before) {
		t.Errorf("the settings after the undo are %+v, want %+v", model.Settings.Settings(), before)
	}
}

// The mirror of a file is taken where a device may set it by the settings (an http or https address, or none), and is what the
// computer has otherwise: a file with another is no reason to refuse the rest of it, which a device that is a version behind or
// ahead sends all the same.
func TestABackupFromADeviceTakesAMirrorOnlyWhereItsSettingsWould(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	const stored = "https://gh-proxy.org/"
	for _, c := range []struct{ name, value, want string }{
		{"an address", `"http://mirror.example/"`, "http://mirror.example/"},
		{"with spaces around it", `"  https://mirror.example/  "`, "https://mirror.example/"},
		{"none", `""`, ""},
		{"the stored one", `"` + stored + `"`, stored},
		{"another scheme", `"ftp://mirror.example/"`, stored},
		{"a script", `"javascript:alert(1)"`, stored},
		{"no host", `"https://"`, stored},
		{"a space in it", `"https://mirror example/"`, stored},
		{"not text", `5`, stored},
	} {
		model.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
			current.UpdateMirror, current.Theme = stored, settings.ThemeSystem
			return current
		})
		status, _ := importBackup(t, server, session, backupFile(`{"theme":"dark","updateMirror":`+c.value+`}`), true)
		if got := model.Settings.Settings(); status != http.StatusOK || got.UpdateMirror != c.want || got.Theme != settings.ThemeDark {
			t.Errorf("%s: %d, mirror %q, want %q, and the theme %q is the file's", c.name, status, got.UpdateMirror, c.want, got.Theme)
		}
	}
}

// What another device changes while a file is applied is kept. The import was read from the settings, made, and written over them
// whatever they were by then, so that a change that came between was undone, and was not in what the undo took back.
func TestBackupApplyKeepsAConcurrentChange(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	themes := []string{"dark", "light"}
	languages := []string{"english", "simplifiedChinese"}
	for round := 0; round < 300; round++ {
		theme, language := themes[round%2], languages[round%2]
		file := backupRequest(backupFile(`{"theme":"`+theme+`"}`), true)
		start := make(chan struct{})
		var statuses [2]int
		var failures [2]error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			statuses[0], failures[0] = requestStatus(http.MethodPost, server.BaseURL()+"/api/backup", session, file)
		}()
		go func() {
			defer wg.Done()
			<-start
			statuses[1], failures[1] = requestStatus(http.MethodPut, server.BaseURL()+"/api/settings", session, `{"language":"`+language+`"}`)
		}()
		close(start)
		wg.Wait()
		if failures[0] != nil || failures[1] != nil || statuses[0] != http.StatusOK || statuses[1] != http.StatusOK {
			t.Fatalf("round %d: %d %v, %d %v", round, statuses[0], failures[0], statuses[1], failures[1])
		}
		if got := model.Settings.Settings(); got.Theme != settings.ThemePreference(theme) || got.Language != settings.LanguagePreference(language) {
			t.Fatalf("round %d: theme %q and language %q, want %q and %q: the change of one was lost to the other", round, got.Theme, got.Language, theme, language)
		}
	}
}

// The same of the undo: a change that comes while an import is taken back is not undone with it. The undo looked at the settings, and
// wrote the old ones, in two steps, and a change that came between was written over.
func TestBackupUndoKeepsAConcurrentChange(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	languages := []string{"english", "simplifiedChinese"}
	file := backupRequest(backupFile(`{"theme":"dark"}`), true)
	for round := 0; round < 300; round++ {
		language := languages[round%2]
		model.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
			current.Theme, current.Language = settings.ThemeSystem, settings.LanguageSystem
			return current
		})
		if status, err := requestStatus(http.MethodPost, server.BaseURL()+"/api/backup", session, file); status != http.StatusOK || err != nil {
			t.Fatalf("round %d: the import answered %d %v", round, status, err)
		}
		start := make(chan struct{})
		var statuses [2]int
		var failures [2]error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			statuses[0], failures[0] = requestStatus(http.MethodPost, server.BaseURL()+"/api/backup/undo", session, "")
		}()
		go func() {
			defer wg.Done()
			<-start
			statuses[1], failures[1] = requestStatus(http.MethodPut, server.BaseURL()+"/api/settings", session, `{"language":"`+language+`"}`)
		}()
		close(start)
		wg.Wait()
		if failures[0] != nil || failures[1] != nil || statuses[1] != http.StatusOK || statuses[0] != http.StatusOK && statuses[0] != http.StatusConflict {
			t.Fatalf("round %d: %d %v, %d %v", round, statuses[0], failures[0], statuses[1], failures[1])
		}
		got := model.Settings.Settings()
		if got.Language != settings.LanguagePreference(language) {
			t.Fatalf("round %d: the language is %q, want %q: the change was written over by the undo", round, got.Language, language)
		}
		// Either the undo came first, and took the import back, or the change did, and the import is not taken back.
		if undone := statuses[0] == http.StatusOK; undone != (got.Theme == settings.ThemeSystem) {
			t.Fatalf("round %d: the undo answered %d and the theme is %q", round, statuses[0], got.Theme)
		}
	}
}

// An import that is applied and cannot be saved is in effect: the answer says so (settingsNotSaved), and the import can be taken
// back, as one that was saved can. The record of what it changed was made after the answer was written, which it was not, so that
// the import was in effect with nothing to take it back.
func TestABackupThatCannotBeSavedCanBeUndone(t *testing.T) {
	store := &refusingStore{MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
	model := unsavedModel(t, store, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	store.refuse(errors.New("the disk is full"))
	file := backupRequest(backupFile(`{"theme":"dark"}`), true)
	answer := call(t, http.MethodPost, server.BaseURL()+"/api/backup", session, file, nil)
	if answer.status != http.StatusInternalServerError || answer.refusal.Code != pair.CodeSettingsNotSaved {
		t.Fatalf("apply: %d %s", answer.status, answer.body)
	}
	if model.Settings.Settings().Theme != settings.ThemeDark {
		t.Fatal("the import is in effect until the application ends")
	}
	answer = call(t, http.MethodPost, server.BaseURL()+"/api/backup/undo", session, "", nil)
	if answer.status == http.StatusConflict {
		t.Fatalf("the import is in effect, and there is nothing to take it back: %d %s", answer.status, answer.body)
	}
	if answer.status != http.StatusInternalServerError || answer.refusal.Code != pair.CodeSettingsNotSaved {
		t.Errorf("the undo cannot be saved either: %d %s", answer.status, answer.body)
	}
	if model.Settings.Settings().Theme != settings.ThemeSystem {
		t.Error("the import is taken back, whether or not the settings can be saved")
	}
	// It is taken back once.
	store.refuse(nil)
	if answer = call(t, http.MethodPost, server.BaseURL()+"/api/backup/undo", session, "", nil); answer.status != http.StatusConflict || answer.refusal.Code != pair.CodeNothingToUndo {
		t.Errorf("twice: %d %s", answer.status, answer.body)
	}
	// And one that is saved after the store works again is saved, and taken back as well.
	if answer = call(t, http.MethodPost, server.BaseURL()+"/api/backup", session, file, nil); answer.status != http.StatusOK {
		t.Fatalf("apply once the store saves: %d %s", answer.status, answer.body)
	}
	if store.Load().Theme != settings.ThemeDark {
		t.Error("the import is saved")
	}
	if answer = call(t, http.MethodPost, server.BaseURL()+"/api/backup/undo", session, "", nil); answer.status != http.StatusOK || store.Load().Theme != settings.ThemeSystem {
		t.Errorf("undo once the store saves: %d %s", answer.status, answer.body)
	}
}

// A file with more in a list than an import takes is refused as a file that is no export, with the list and the number said.
func TestABackupWithMoreEntriesThanItTakesIsRefused(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	folders := make([]string, settings.MaxImportedProjects+1)
	for i := range folders {
		folders[i] = fmt.Sprintf("/work/project-%05d", i)
	}
	list, err := json.Marshal(folders)
	if err != nil {
		t.Fatal(err)
	}
	for _, apply := range []bool{false, true} {
		answer := call(t, http.MethodPost, server.BaseURL()+"/api/backup", session, backupRequest(backupFile(`{"projects":`+string(list)+`}`), apply), nil)
		if answer.status != http.StatusBadRequest || answer.refusal.Code != pair.CodeNotExport ||
			!strings.Contains(answer.refusal.Error, fmt.Sprintf("more than %d entries in projects", settings.MaxImportedProjects)) {
			t.Errorf("apply %v: %d %s", apply, answer.status, answer.body)
		}
	}
	if len(model.Settings.Settings().Projects) != 0 {
		t.Error("a file that is refused changes nothing")
	}
}

// A file as large as the settings read is read, however it is sent: as the object that it is, or as the text that holds it, which is
// what the web interface sends, and in which every line break and every quote takes two characters. The body of the import was held
// to that of a request of the interface (1 MiB), so that a file of more than half of it was refused as a request that is too large
// (413) when it was sent as text, and so was a file of the object form that had a few bytes less than the largest that is read.
func TestABackupAsLargeAsTheSettingsReadIsReadHoweverItIsSent(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	// exportOf is a file of an export of size bytes: valid JSON, made as long by white (of one byte) before its last brace, and not after
	// it, where the object that holds it would leave it out. A line break is the white space that takes two characters in a text.
	exportOf := func(size int, white string) string {
		file := backupFile(`{"theme":"dark"}`)
		if size < len(file) || len(white) != 1 {
			t.Fatalf("a file of %d bytes, made of %q, is not the export that it holds", size, white)
		}
		return file[:len(file)-1] + strings.Repeat(white, size-len(file)) + "}"
	}
	// asObject has the file in the request as it is, and not as json.Marshal writes it (which leaves the white space out); asText has
	// the text that holds it.
	asObject := func(file string, apply bool) string {
		return `{"bundle":` + file + `,"apply":` + strconv.FormatBool(apply) + `}`
	}
	asText := func(file string, apply bool) string {
		body, err := json.Marshal(map[string]any{"bundle": file, "apply": apply})
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	post := func(body string) answered {
		t.Helper()
		return call(t, http.MethodPost, server.BaseURL()+"/api/backup", session, body, nil)
	}
	for form, request := range map[string]func(string, bool) string{"an object": asObject, "a text": asText} {
		for _, apply := range []bool{false, true} {
			name := fmt.Sprintf("%s, apply %v", form, apply)
			model.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
				current.Theme = settings.ThemeSystem
				return current
			})
			// The largest file that is read: its theme is the file's where it is applied, and is said to be a change where it is not.
			answer := post(request(exportOf(settings.MaxExportSize, "\n"), apply))
			if answer.status != http.StatusOK || !strings.Contains(answer.body, `"field":"theme"`) || !strings.Contains(answer.body, `"applied":`+strconv.FormatBool(apply)) {
				t.Errorf("%s, the largest file: %d %.200s", name, answer.status, answer.body)
			}
			if dark := model.Settings.Settings().Theme == settings.ThemeDark; dark != apply {
				t.Errorf("%s, the largest file: the theme is the file's: %v", name, dark)
			}
			// A byte more is no export, which the answer says: it is not said to be a request that is too large.
			answer = post(request(exportOf(settings.MaxExportSize+1, "\n"), apply))
			if answer.status != http.StatusBadRequest || answer.refusal.Code != pair.CodeNotExport {
				t.Errorf("%s, a byte more than is read: %d %.200s", name, answer.status, answer.body)
			}
		}
	}
	// A request of more than the largest file takes as text, with what is around it, is too large, and the limit that it names is that.
	most := 2*settings.MaxExportSize + 4096
	answer := post(`{"bundle":"` + strings.Repeat("x", most) + `","apply":false}`)
	if answer.status != http.StatusRequestEntityTooLarge || answer.refusal.Code != pair.CodeRequestTooLarge || !strings.Contains(answer.refusal.Error, fmt.Sprintf("%d bytes", most)) {
		t.Errorf("a request of more than %d bytes: %d %.200s", most, answer.status, answer.body)
	}
	// The other routes keep to the size of a request of the interface: a body that an import reads is too large for a task.
	size := settings.MaxExportSize + settings.MaxExportSize/2
	answer = call(t, http.MethodPost, server.BaseURL()+"/api/tasks", session, `{"operation":"install","sdk":"go","version":"`+strings.Repeat("1", size)+`"}`, nil)
	if answer.status != http.StatusRequestEntityTooLarge || answer.refusal.Code != pair.CodeRequestTooLarge {
		t.Errorf("a task of %d bytes: %d %.200s", size, answer.status, answer.body)
	}
	if answer = post(asText(exportOf(size, " "), false)); answer.status != http.StatusBadRequest || answer.refusal.Code != pair.CodeNotExport {
		t.Errorf("a file of %d bytes: %d %.200s", size, answer.status, answer.body)
	}
}

// The file that every paired device may read leaves out the variables that carry a credential, whatever they are called.
func TestTheBackupAPairedDeviceReadsHoldsNoCredential(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	model.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
		current.ExtraEnvironment = map[string]string{ //nolint:gosec // G101: the credentials are the test's own, and what it is about is that they are left out.
			"HTTPS_PROXY": "http://alice:hunter2@proxy.corp:8080", "NPM_CONFIG_REGISTRY": "https://bob:s3cret@registry.corp/",
			"GH_PAT": "ghp_abcdef", "VFOX_NODE_MIRROR": "https://m.example", "HTTP_PROXY": "http://proxy:8080",
		}
		return current
	})
	status, text := send(t, http.MethodGet, server.BaseURL()+"/api/backup", session, "", "")
	if status != http.StatusOK {
		t.Fatalf("%d %s", status, text)
	}
	for _, leaked := range []string{"hunter2", "s3cret", "ghp_abcdef", "HTTPS_PROXY", "NPM_CONFIG_REGISTRY", "GH_PAT"} {
		if strings.Contains(text, leaked) {
			t.Errorf("the export holds %q: %s", leaked, text)
		}
	}
	for _, kept := range []string{"VFOX_NODE_MIRROR", "HTTP_PROXY"} {
		if !strings.Contains(text, kept) {
			t.Errorf("the export lacks %q: %s", kept, text)
		}
	}
}
