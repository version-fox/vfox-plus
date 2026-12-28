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

package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// shows reads read until it says what want asks, as the window reads a resource on every frame: what a call marked is loaded again then.
func shows[T any](t *testing.T, what string, read func() Resource[T], want func(T) bool) {
	t.Helper()
	waitFor(t, what, func() bool {
		r := read()
		v, ok := r.Value()
		return !r.Loading() && ok && want(v)
	})
}

// unsaved fails the test unless err says that the computer made the change and could not save the settings.
func unsaved(t *testing.T, err error) {
	t.Helper()
	if !Unsaved(err) {
		t.Fatalf("the call returned %v, want a change that could not be saved", err)
	}
}

// A change that the computer made and could not save the settings of is a change that was made: the call says so (Unsaved), and what it
// changes is read again, as after a call that succeeded.
func TestAChangeThatTheComputerCouldNotSaveIsReadAgainAsOneThatWasMade(t *testing.T) {
	t.Run("the search of a plugin", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		versions := func() Resource[[]remote.AvailableVersion] { return svc.Versions("java", "") }
		profile := func() Resource[*remote.Profile] { return svc.Profile("java") }
		loaded(t, versions)
		loaded(t, profile)
		before := svc.ProfileTook("java")
		d.notSaving(http.MethodPut, "/api/sdks/java/search")
		unsaved(t, svc.SetSearch(t.Context(), "java", "all"))
		if took := svc.ProfileTook("java"); took <= before {
			t.Errorf("the change is not taken: the clock stands at %d, and was at %d", took, before)
		}
		shows(t, "the versions of the new search", versions, func(v []remote.AvailableVersion) bool { return v[0].Note == "search all" })
		shows(t, "the new search", profile, func(p *remote.Profile) bool { return p.Search.Current == "all" })
	})
	t.Run("a variable of a plugin", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		profile := func() Resource[*remote.Profile] { return svc.Profile("java") }
		loaded(t, profile)
		d.notSaving(http.MethodPut, "/api/sdks/java/variables")
		unsaved(t, svc.SetVariable(t.Context(), "java", "VFOX_MIRROR", "https://mirror.test"))
		shows(t, "the variable", profile, func(p *remote.Profile) bool { return p.Variables[0].Value == "https://mirror.test" })
	})
	t.Run("the settings", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Settings)
		before := svc.SettingsTook()
		d.notSaving(http.MethodPut, "/api/settings")
		language := "simplifiedChinese"
		_, err := svc.PutSettings(t.Context(), remote.SettingsPatch{Language: &language})
		unsaved(t, err)
		if took := svc.SettingsTook(); took <= before {
			t.Errorf("the change is not taken: the clock stands at %d, and was at %d", took, before)
		}
		shows(t, "the language", svc.Settings, func(s remote.AppSettings) bool { return s.Language == language })
	})
	t.Run("how other devices connect", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Web)
		before := svc.WebTook()
		d.notSaving(http.MethodPut, "/api/web")
		on := true
		_, err := svc.PutWeb(t.Context(), remote.WebPatch{Lightweight: &on})
		unsaved(t, err)
		if took := svc.WebTook(); took <= before {
			t.Errorf("the change is not taken: the clock stands at %d, and was at %d", took, before)
		}
		shows(t, "the lightweight mode", svc.Web, func(w remote.WebState) bool { return w.Lightweight })
	})
	t.Run("another port", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Web)
		d.notSaving(http.MethodPut, "/api/web")
		port := 9000
		_, err := svc.PutWeb(t.Context(), remote.WebPatch{Port: &port})
		unsaved(t, err)
		// The computer put the port in force, which ends the sessions, the phone's too.
		if got := svc.Status().Session; got != NeedsPairing {
			t.Errorf("the phone is %v after the port changed, want it to pair again", got)
		}
	})
	t.Run("a project added and removed", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		folder := loaded(t, svc.Projects).Suggestions[0]
		listed := func(p remote.Projects) bool {
			return slices.ContainsFunc(p.Projects, func(one remote.Project) bool { return one.Path == folder })
		}
		d.notSaving(http.MethodPost, "/api/projects")
		unsaved(t, svc.AddProject(t.Context(), folder))
		shows(t, "the project", svc.Projects, listed)
		d.notSaving(http.MethodDelete, "/api/projects")
		unsaved(t, svc.RemoveProject(t.Context(), folder))
		shows(t, "the project gone", svc.Projects, func(p remote.Projects) bool { return !listed(p) })
	})
	t.Run("a finding ignored and shown again", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		doctor := func() Resource[remote.DoctorReport] { return svc.Doctor("", "") }
		loaded(t, doctor)
		reads := func() int { return d.count("/api/doctor") }
		again := func(what string, change func() error) {
			t.Helper()
			before := reads()
			d.notSaving(http.MethodPost, "/api/doctor/ignore")
			d.notSaving(http.MethodDelete, "/api/doctor/ignore")
			unsaved(t, change())
			waitFor(t, "the health to be read again after "+what, func() bool { doctor(); return reads() > before })
		}
		place := svc.Place()
		again("ignoring", func() error {
			_, err := svc.IgnoreFindingAt(t.Context(), place, remote.DoctorFinding{ID: "sdk.drift", Sdk: "java", Version: "21"})
			return err
		})
		again("showing it again", func() error { return svc.RestoreFindingAt(t.Context(), place, "sdk.drift:java@21") })
	})
}

// A refusal that says nothing of saving is a change that was not made: nothing is read again for it.
func TestARefusalOfAChangeIsNoChangeThatCouldNotBeSaved(t *testing.T) {
	d := newDesktop(t)
	svc := paired(t, d)
	profile := func() Resource[*remote.Profile] { return svc.Profile("java") }
	loaded(t, profile)
	reads := d.count("/api/sdks/java/profile")
	d.fail(http.MethodPut, "/api/sdks/java/variables", http.StatusInternalServerError)
	err := svc.SetVariable(t.Context(), "java", "VFOX_MIRROR", "https://mirror.test")
	if err == nil || Unsaved(err) || !strings.Contains(err.Error(), "the test asked for this failure") {
		t.Fatalf("the call returned %v", err)
	}
	loaded(t, profile)
	if n := d.count("/api/sdks/java/profile"); n != reads {
		t.Errorf("the profile was read %d times after a change that was refused, and %d times before", n, reads)
	}
}
