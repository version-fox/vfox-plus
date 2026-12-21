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

package notice_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// What a journal keeps is what the next run reads: the notices, what was read of them and when, and what they said.
func TestTheFileStoreKeepsTheJournalsOfEveryEnvironment(t *testing.T) {
	store := &notice.FileStore{Path: filepath.Join(t.TempDir(), "settings", "notices.json")}
	if got := store.Load(""); got != nil {
		t.Fatalf("a store that has no file holds %v", got)
	}

	computer := notice.NewJournal(nil)
	computer.Observe(at(0), []notice.Item{
		project("/p/api", "nodejs 22"),
		notice.FindingItem(vfox.DoctorFinding{ID: "sdk.drift", Sdk: "go", Version: "1.27.0", Severity: "warn", Message: "changed",
			Detail: map[string]string{"head": "a -> b"}, Hints: []string{"reinstall"}, Fix: []string{"vfox install --reinstall go@1.27.0"}}),
	}, nobody)
	computer.Read(at(1), "project:/p/api")
	wsl := notice.NewJournal(nil)
	wsl.Observe(at(2), []notice.Item{notice.SystemItem(2)}, nobody)

	if err := store.Save("", computer.Entries()); err != nil {
		t.Fatal(err)
	}
	if err := store.Save("wsl:Ubuntu", wsl.Entries()); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(store.Path); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("the file is %v, %v", info, err)
		}
	}

	again := &notice.FileStore{Path: store.Path}
	kept := notice.NewJournal(again.Load(""))
	kept.Observe(at(50), []notice.Item{
		project("/p/api", "nodejs 22"),
		notice.FindingItem(vfox.DoctorFinding{ID: "sdk.drift", Sdk: "go", Version: "1.27.0", Severity: "warn", Message: "changed",
			Detail: map[string]string{"head": "a -> b"}, Hints: []string{"reinstall"}, Fix: []string{"vfox install --reinstall go@1.27.0"}}),
	}, nobody)
	got := kept.Snapshot().Notices
	if len(got) != 2 || got[0].State != notice.StateNew || got[1].State != notice.StateRead || !got[1].Read.Equal(at(1)) || !got[1].First.Equal(at(0)) {
		t.Fatalf("%+v", got)
	}
	if finding := got[0].Finding; finding == nil || finding.Action != vfox.ActionReinstall || finding.Detail["head"] != "a -> b" ||
		!slices.Equal(finding.Hints, []string{"reinstall"}) {
		t.Errorf("%+v", finding)
	}
	if other := again.Load("wsl:Ubuntu"); len(other) != 1 || other[0].ID != "system" || other[0].Found != 2 {
		t.Errorf("%+v", other)
	}
	// What was read is not written again by what is observed: a notice that is seen again changes nothing that is kept.
	same := notice.NewJournal(again.Load(""))
	if changes := same.Observe(at(60), []notice.Item{project("/p/api", "nodejs 22")}, func(e notice.Entry) bool { return e.Kind != notice.KindProject }); changes.Stored {
		t.Errorf("%+v", changes)
	}

	// An environment without notices is forgotten, and the file with the last of them.
	if err := store.Save("wsl:Ubuntu", nil); err != nil {
		t.Fatal(err)
	}
	if got := again.Load("wsl:Ubuntu"); got != nil || len(again.Load("")) == 0 {
		t.Errorf("%v %v", got, again.Load(""))
	}
	if err := store.Save("", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is there: %v", err)
	}
	if err := store.Save("", nil); err != nil {
		t.Errorf("saving nothing where there is nothing: %v", err)
	}
}

// A file that cannot be used holds nothing, and what is kept next replaces it.
func TestTheFileStoreIgnoresAFileThatItCannotUse(t *testing.T) {
	for name, content := range map[string]string{
		"not JSON":       "{",
		"a later schema": `{"schema": 2, "environments": {"": [{"id": "system", "kind": "system"}]}}`,
		"another shape":  `[1, 2]`,
		"empty":          ``,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "notices.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			store := &notice.FileStore{Path: path}
			if got := store.Load(""); got != nil {
				t.Errorf("holds %v", got)
			}
			journal := notice.NewJournal(nil)
			journal.Observe(at(0), []notice.Item{notice.SystemItem(1)}, nobody)
			if err := store.Save("", journal.Entries()); err != nil {
				t.Fatal(err)
			}
			if got := store.Load(""); len(got) != 1 || got[0].ID != "system" {
				t.Errorf("holds %v", got)
			}
		})
	}
	// A file with the mark of UTF-8, which some editors write, is read.
	path := filepath.Join(t.TempDir(), "notices.json")
	if err := os.WriteFile(path, []byte("\xef\xbb\xbf"+`{"schema": 1, "environments": {"": [{"id": "system", "kind": "system", "first": "2026-12-09T10:00:00Z"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := (&notice.FileStore{Path: path}).Load(""); len(got) != 1 || got[0].ID != "system" {
		t.Errorf("holds %v", got)
	}
}

// What the interfaces get is language-neutral data with the finding that vfox made, the times as strings, and no
// facts: those are the journal's.
func TestTheWireShapeOfASnapshot(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{
		project("/p/api", "nodejs 22"),
		notice.FindingItem(vfox.DoctorFinding{ID: "alias.dangling", Sdk: "nodejs", Severity: "info", Message: "alias lts names nothing",
			Fix: []string{"vfox alias unset nodejs lts"}}),
	}, nobody)
	j.Read(at(1), "project:/p/api")
	j.Observe(at(2), []notice.Item{project("/p/api", "nodejs 22"), notice.SystemItem(3)}, nobody)
	encoded, err := json.Marshal(j.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Notices []map[string]any `json:"notices"`
		Unread  int              `json:"unread"`
	}
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Unread != 1 || len(wire.Notices) != 3 {
		t.Fatalf("%s", encoded)
	}
	system := wire.Notices[0]
	if system["id"] != "system" || system["state"] != "new" || system["kind"] != "system" || system["found"] != float64(3) ||
		system["first"] != "2026-12-09T10:02:00Z" {
		t.Errorf("%v", system)
	}
	if _, has := system["read"]; has {
		t.Errorf("a notice that was not read has a time of reading: %v", system)
	}
	read := wire.Notices[1]
	if read["state"] != "read" || read["read"] != "2026-12-09T10:01:00Z" || read["path"] != "/p/api" || read["name"] != "api" {
		t.Errorf("%v", read)
	}
	if missing, _ := read["missing"].([]any); len(missing) != 1 || !reflect.DeepEqual(missing[0], map[string]any{"sdk": "nodejs", "required": "22"}) {
		t.Errorf("%v", read["missing"])
	}
	resolved := wire.Notices[2]
	finding, _ := resolved["finding"].(map[string]any)
	if resolved["state"] != "resolved" || resolved["resolved"] != "2026-12-09T10:02:00Z" || finding["action"] != "unsetAlias" ||
		finding["alias"] != "lts" || finding["id"] != "alias.dangling" || finding["message"] != "alias lts names nothing" {
		t.Errorf("%v", resolved)
	}
	if strings.Contains(string(encoded), "facts") || strings.Contains(string(encoded), "readFacts") {
		t.Errorf("the facts are on the wire: %s", encoded)
	}
}

// The IDs and the facts of the items that the sources make.
func TestTheItemsOfTheSources(t *testing.T) {
	one := project("/srv/api", "nodejs 22", "go 1.27")
	if one.ID != "project:/srv/api" || one.Kind != notice.KindProject || one.Severity != notice.SeverityError || one.Name != "api" ||
		!slices.Equal(one.Facts, []string{"go 1.27", "nodejs 22"}) {
		t.Errorf("%+v", one)
	}
	if system := notice.SystemItem(3); system.ID != "system" || system.Severity != notice.SeverityNotice || len(system.Facts) != 3 {
		t.Errorf("%+v", system)
	}
	if huge := notice.SystemItem(1 << 20); len(huge.Facts) != 1000 || huge.Found != 1<<20 {
		t.Errorf("%d facts, %d found", len(huge.Facts), huge.Found)
	}
	alias := notice.FindingItem(vfox.DoctorFinding{ID: "alias.dangling", Sdk: "nodejs", Severity: "warn", Fix: []string{"vfox alias unset nodejs lts"}})
	if alias.ID != "finding:alias.dangling:nodejs@:lts" || alias.Finding.Alias != "lts" || alias.Finding.Action != vfox.ActionUnsetAlias {
		t.Errorf("%+v", alias)
	}
	// How bad a finding is counts up to the severity that it has.
	severities := func(item notice.Item) []string {
		var got []string
		for _, fact := range item.Facts {
			if v, ok := strings.CutPrefix(fact, "severity:"); ok {
				got = append(got, v)
			}
		}
		return got
	}
	for severity, want := range map[string][]string{
		"error": {"info", "warn", "error"}, "warn": {"info", "warn"}, "info": {"info"}, "strange": nil,
	} {
		if got := severities(notice.FindingItem(vfox.DoctorFinding{ID: "x", Severity: severity})); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", severity, got, want)
		}
	}
}

// Two findings of one check, one plugin and one version are told apart by the order in which they were listed, so that
// neither takes the place of the other.
func TestTwoFindingsThatAreAlikeAreTwoNotices(t *testing.T) {
	j := notice.NewJournal(nil)
	same := finding("path.shadowed", "", "", "warn", "node is shadowed")
	other := finding("path.shadowed", "", "", "warn", "go is shadowed")
	if same.ID != other.ID {
		t.Fatalf("the test needs findings that have one ID: %q %q", same.ID, other.ID)
	}
	j.Observe(at(0), []notice.Item{same, other}, nobody)
	if got := j.Snapshot().Notices; len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}

// A file that cannot be read for a reason other than its absence is not taken for an empty one: a save
// refuses to write over it, so the entries of the other environments in it are kept.
func TestSaveRefusesAFileThatCannotBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	path := filepath.Join(t.TempDir(), "notices.json")
	store := &notice.FileStore{Path: path}
	if err := store.Save("local", []notice.Entry{{ID: "kept"}}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path) //nolint:gosec // The file of the test.
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
	if err := store.Save("ssh", []notice.Entry{{ID: "new"}}); err == nil {
		t.Fatal("a save over a file that cannot be read succeeded")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path) //nolint:gosec // The file of the test.
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("the file changed: %s", after)
	}
}
