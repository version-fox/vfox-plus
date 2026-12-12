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
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// What a write of the computer answers says its state as it was when the computer made it. Of two that are asked for at once,
// and come the other way round, the one that comes last may be the older: the phone does not show either of them, but reads the
// computer once both have come, and shows what the computer has, which is what the last of them made.
func TestTheAnswersOfWritesThatAreAskedForAtOnceAreNotShownButReadAgain(t *testing.T) {
	// overlapping asks first, whose answer is held, and then second, which is answered at once, and lets the first answer go.
	overlapping := func(t *testing.T, d *desktop, method, path string, first, second func(context.Context) error) {
		t.Helper()
		arrived, release := d.holdAnswer(method, path, nil)
		done := make(chan error, 1)
		go func() { done <- first(t.Context()) }()
		<-arrived
		if err := second(t.Context()); err != nil {
			t.Fatalf("the second write: %v", err)
		}
		release()
		if err := <-done; err != nil {
			t.Fatalf("the first write: %v", err)
		}
	}
	t.Run("how other devices connect", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Web)
		on, off := true, false
		overlapping(t, d, http.MethodPut, "/api/web",
			func(ctx context.Context) error {
				_, err := svc.PutWeb(ctx, remote.WebPatch{Lightweight: &on})
				return err
			},
			func(ctx context.Context) error {
				_, err := svc.PutWeb(ctx, remote.WebPatch{Lightweight: &off})
				return err
			})
		if got := loaded(t, svc.Web); got.Lightweight {
			t.Errorf("the computer has lightweight mode off, and the phone says %+v", got)
		}
	})

	t.Run("the settings of the application", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Settings)
		chinese, english := remote.LanguageSimplifiedChinese, remote.LanguageEnglish
		overlapping(t, d, http.MethodPut, "/api/settings",
			func(ctx context.Context) error {
				_, err := svc.PutSettings(ctx, remote.SettingsPatch{Language: &chinese})
				return err
			},
			func(ctx context.Context) error {
				_, err := svc.PutSettings(ctx, remote.SettingsPatch{Language: &english})
				return err
			})
		if got := loaded(t, svc.Settings); got.Language != remote.LanguageEnglish {
			t.Errorf("the computer has the language English, and the phone says %+v", got)
		}
	})

	t.Run("the projects", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Projects)
		// The first adds a project, and the second forgets another one, which the computer then has alone.
		overlapping(t, d, http.MethodPost, "/api/projects",
			func(ctx context.Context) error { return svc.AddProject(ctx, "/work/web") },
			func(ctx context.Context) error { return svc.RemoveProject(ctx, "/work/app") })
		if got := folders(loaded(t, svc.Projects)); !slices.Equal(got, []string{"/work/web"}) {
			t.Errorf("the computer has the project /work/web alone, and the phone says %q", got)
		}
	})

	t.Run("the environments", func(t *testing.T) {
		d := twoEnvironments(t)
		svc := paired(t, d)
		loaded(t, svc.Environments)
		// The first looks again, and the second starts the container, which the computer then has running.
		overlapping(t, d, http.MethodPost, "/api/environments/refresh",
			func(ctx context.Context) error { return svc.RefreshEnvironments(ctx) },
			func(ctx context.Context) error { return svc.StartEnvironment(ctx, stoppedBox) })
		got := loaded(t, svc.Environments)
		i := slices.IndexFunc(got.Environments, func(e remote.Environment) bool { return e.ID == stoppedBox })
		if i < 0 || !got.Environments[i].Running {
			t.Errorf("the computer has the container running, and the phone says %+v", got.Environments)
		}
	})

	// A change of the configuration of vfox has no answer that is shown: the computer is read again, and says what it has.
	t.Run("the configuration of vfox", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Inventory)
		overlapping(t, d, http.MethodPut, "/api/config",
			func(ctx context.Context) error { return svc.PutConfig(ctx, "proxy.url", "http://first:1") },
			func(ctx context.Context) error { return svc.PutConfig(ctx, "proxy.url", "http://second:2") })
		got := loaded(t, svc.Inventory)
		i := slices.IndexFunc(got.Config.Value, func(e remote.ConfigEntry) bool { return e.Key == "proxy.url" })
		if i < 0 || got.Config.Value[i].Value != "http://second:2" {
			t.Errorf("the computer has the second address, and the phone says %+v", got.Config.Value)
		}
	})

	t.Run("one write, whose answer is shown at once", func(t *testing.T) {
		d := newDesktop(t)
		svc := paired(t, d)
		loaded(t, svc.Web)
		before := d.count("/api/web")
		on := true
		if _, err := svc.PutWeb(t.Context(), remote.WebPatch{Lightweight: &on}); err != nil {
			t.Fatal(err)
		}
		if res := svc.Web(); res.Loading() {
			t.Errorf("the phone reads the computer again after a write that was alone")
		}
		if got := loaded(t, svc.Web); !got.Lightweight || d.count("/api/web") != before {
			t.Errorf("the phone says %+v after %d reads, want the answer of the write and none more", got, d.count("/api/web")-before)
		}
	})
}

// A write that is asked for while another waits, as the start of an environment does for as long as the computer waits for a
// password, is not left unsaid until the other ends: the answer of the one that ends is not shown, as it may be older than
// what the other has made, but the computer is read at once, and says what it has.
func TestAWriteThatEndsWhileAnotherWaitsIsReadAtOnce(t *testing.T) {
	d := twoEnvironments(t)
	svc := paired(t, d)
	loaded(t, svc.Environments)
	arrived, release := d.holdAnswer(http.MethodPost, "/api/environments/"+stoppedBox+"/start", nil)
	done := make(chan error, 1)
	go func() { done <- svc.StartEnvironment(t.Context(), stoppedBox) }()
	<-arrived
	// A distribution that the computer finds meanwhile, which the person asks it to look for.
	d.mu.Lock()
	d.environments = append(d.environments, remote.Environment{ID: "wsl:Debian", Kind: remote.EnvironmentWSL, Name: "Debian", Running: true})
	d.mu.Unlock()
	if err := svc.RefreshEnvironments(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the environments that the computer found", func() bool {
		listed, _ := svc.Environments().Value()
		return slices.ContainsFunc(listed.Environments, func(e remote.Environment) bool { return e.ID == "wsl:Debian" })
	})
	release()
	if err := <-done; err != nil {
		t.Fatalf("the start: %v", err)
	}
}
