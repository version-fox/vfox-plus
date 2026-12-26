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
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// platformAsset is the file of the release that updates this copy of the
// application, if there is one: that of this platform and of how the application
// was installed (the .deb for a copy of dpkg, the .snap for one of snapd, the
// .tar.gz for the others). It is a variable so that tests can name another.
var platformAsset = func(release update.Release) (update.Asset, bool) {
	return update.PlatformAsset(release, "", "", update.CurrentInstallation())
}

// checkRelease asks for the newest release. It is a variable so that tests
// can stub the network.
var checkRelease = func(ctx context.Context) (update.Release, error) {
	return update.Check(ctx, nil, "")
}

// downloadRelease fetches the asset through the mirror and keeps it only when it
// matches the digest GitHub publishes for it. It is a variable so that tests can
// stub the network.
var downloadRelease = func(ctx context.Context, asset update.Asset, mirror string, progress func(float64)) (string, error) {
	return update.Download(ctx, nil, asset, mirror, "", progress)
}

// checkUpdate asks the GitHub API for the newest release, unless a check is
// already running. Silent reports only failures to callers that ask loudly:
// the automatic check on startup never nags, the button does.
func (a *App) checkUpdate(silent bool) {
	state := a.pages.update
	if now := state.Peek(); now.checking || now.downloading {
		return
	}
	state.Update(func(u updateState) updateState {
		u.checking, u.err = true, ""
		return u
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		release, err := checkRelease(ctx)
		a.post(func() {
			state.Update(func(u updateState) updateState {
				u.checking, u.checked = false, true
				if err != nil {
					u.err = a.describeError(err)
					return u
				}
				u.release, u.hasRelease, u.err = release, true, ""
				return u
			})
			switch {
			case silent:
			case err != nil:
				a.notify(a.describeError(err))
			case release.NewerThan(Version):
				a.notify(a.T("updateAvailable", "version", release.Version()))
			default:
				a.notify(a.T("updateUpToDate"))
			}
		})
	}()
}

// autoCheckUpdate is the silent check on startup: it fills the settings page
// when the user opens it, without nagging.
func (a *App) autoCheckUpdate() {
	if now := a.pages.update.Peek(); now.checked || now.checking {
		return
	}
	a.checkUpdate(true)
}

// saveUpdateMirror stores the mirror prefix for GitHub downloads.
func (a *App) saveUpdateMirror(text string) {
	value := strings.TrimSpace(text)
	a.pages.updateMirrorText.Set(value)
	if a.updateSettings(func(s *settings.AppSettings) { s.UpdateMirror = value }) {
		a.notify(a.T("settingsSaved"))
	}
}

// downloadUpdate fetches the asset for this platform, through the mirror
// when one is set, and remembers where it landed. Nothing installs itself:
// the .deb is left for dpkg, the .snap for snapd and the .msixbundle for the
// installer.
func (a *App) downloadUpdate() {
	state := a.pages.update
	now := state.Peek()
	if now.downloading || !now.hasRelease {
		return
	}
	asset, ok := platformAsset(now.release)
	if !ok {
		a.notify(a.T("updateNoAsset"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	state.Update(func(u updateState) updateState {
		u.downloading, u.progress, u.path, u.cancel = true, -1, "", cancel
		return u
	})
	mirror := a.workspace.Settings.Settings().UpdateMirror
	go func() {
		defer cancel()
		path, err := downloadRelease(ctx, asset, mirror, func(fraction float64) {
			a.post(func() {
				state.Update(func(u updateState) updateState {
					u.progress = fraction
					return u
				})
			})
		})
		// A download that the person cancelled is no failure.
		cancelled := errors.Is(ctx.Err(), context.Canceled)
		a.post(func() {
			state.Update(func(u updateState) updateState {
				u.downloading, u.progress, u.cancel = false, -1, nil
				if err == nil && !cancelled {
					u.path = path
				}
				return u
			})
			if err != nil && !cancelled {
				a.notify(a.describeError(err))
			}
		})
	}()
}

// cancelUpdate ends the download of the update that runs.
func (a *App) cancelUpdate() {
	if cancel := a.pages.update.Peek().cancel; cancel != nil {
		cancel()
	}
}

// showReleaseNotes shows what the newest release says of itself, with the buttons that download it, where the application can
// update itself, and that open its page where the rest of the notes are.
func (a *App) showReleaseNotes(release update.Release) {
	a.env.ShowDialog("release-notes", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		lines, truncated := release.Notes()
		_, canDownload := platformAsset(release)
		return kit.DialogSpec{
			Icon: "update", TitleFunc: func() string { return a.T("updateNotesTitle", "version", release.Version()) }, MaxWidth: 640, Tall: true,
			Content: func() {
				mui.ScrollView().Style(s.Grow(1)).Children(func() {
					mui.Column().Style(s.Gap(gapXS), s.Margin(0, gapL, 0, gapL)).Children(func() {
						// The lines of the notes come in one after another, the first eight (kit.Stagger), as the dialog opens on its
						// spring; the blank lines between the paragraphs take no turn.
						turn := 0
						for i, line := range lines {
							if line == "" {
								kit.Gap(k, 0, gapS)
								continue
							}
							kit.Stagger(k, kit.Label(k, line, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable(), kit.Selectable()), turn).Key("line" + itoa(i))
							turn++
						}
						if truncated {
							kit.Label(k, func() string { return a.T("updateNotesMore") }, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
						}
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "notes-page", Kind: kit.TextButton, Icon: "openInNew", Label: a.T("updateOpenReleases"), OnClick: func() { a.openURL(release.Page) }}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: a.T("actionClose"), OnClick: closeDialog}
					})
				},
				func() {
					if !canDownload {
						return
					}
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "notes-download", Kind: kit.FilledButton, Label: a.T("updateDownload"), OnClick: func() {
							closeDialog()
							a.downloadUpdate()
						}}
					})
				},
			},
		}
	})
}
