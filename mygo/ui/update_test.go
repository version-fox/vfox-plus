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
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

func TestUpdateCheckDownloadAndMirror(t *testing.T) {
	oldCheck, oldDownload, oldAsset := checkRelease, downloadRelease, platformAsset
	defer func() { checkRelease, downloadRelease, platformAsset = oldCheck, oldDownload, oldAsset }()
	// The same file on whatever system the test runs on.
	platformAsset = func(release update.Release) (update.Asset, bool) {
		return update.PlatformAsset(release, "linux", "amd64", update.FromDeb)
	}
	checkRelease = func(context.Context) (update.Release, error) {
		return update.Release{
			Tag:  "v9.9.9",
			Page: "https://github.com/version-fox/vfox-plus/releases/tag/v9.9.9",
			Assets: []update.Asset{
				{Name: "vfox-plus_9.9.9_amd64.deb", URL: "https://github.com/version-fox/vfox-plus/releases/download/v9.9.9/vfox-plus_9.9.9_amd64.deb"},
			},
		}, nil
	}
	downloadRelease = func(context.Context, update.Asset, string, func(float64)) (string, error) {
		return "/tmp/vfox-plus_9.9.9_amd64.deb", nil
	}
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Settings")
	ta.mustText("Application updates")
	ta.button("Check for updates")
	ta.until("the available update", func() bool { return ta.text("Update 9.9.9 available") })
	ta.button("Download")
	ta.until("the downloaded path", func() bool { return ta.text("Downloaded to /tmp/vfox-plus_9.9.9_amd64.deb") })
	// The mirror prefix is stored in the settings.
	ta.app.saveUpdateMirror("https://gh-proxy.org/")
	if got := ta.app.workspace.Settings.Settings().UpdateMirror; got != "https://gh-proxy.org/" {
		t.Errorf("mirror = %q", got)
	}
}

// The download is the file of the package manager that owns this copy of the application,
// and none where the release has none of that kind: a .deb does not update a snap.
func TestUpdateDownloadsTheFileOfHowTheApplicationWasInstalled(t *testing.T) {
	oldCheck, oldDownload, oldAsset := checkRelease, downloadRelease, platformAsset
	defer func() { checkRelease, downloadRelease, platformAsset = oldCheck, oldDownload, oldAsset }()
	const base = "https://github.com/version-fox/vfox-plus/releases/download/v9.9.9/"
	release := update.Release{Tag: "v9.9.9", Page: "https://github.com/version-fox/vfox-plus/releases/tag/v9.9.9", Assets: []update.Asset{
		{Name: "vfox-plus-9.9.9-linux-x64.tar.gz", URL: base + "vfox-plus-9.9.9-linux-x64.tar.gz"},
		{Name: "vfox-plus_9.9.9_amd64.snap", URL: base + "vfox-plus_9.9.9_amd64.snap"},
		{Name: "vfox-plus_9.9.9_amd64.deb", URL: base + "vfox-plus_9.9.9_amd64.deb"},
	}}
	checkRelease = func(context.Context) (update.Release, error) { return release, nil }
	downloadRelease = func(_ context.Context, asset update.Asset, _ string, _ func(float64)) (string, error) {
		return "/tmp/vfox-plus-update-1/" + asset.Name, nil
	}
	for _, c := range []struct {
		name         string
		installation update.Installation
		want         string
	}{
		{"deb", update.FromDeb, "vfox-plus_9.9.9_amd64.deb"},
		{"snap", update.FromSnap, "vfox-plus_9.9.9_amd64.snap"},
		{"standalone", update.Standalone, "vfox-plus-9.9.9-linux-x64.tar.gz"},
	} {
		t.Run(c.name, func(t *testing.T) {
			platformAsset = func(release update.Release) (update.Asset, bool) {
				return update.PlatformAsset(release, "linux", "amd64", c.installation)
			}
			ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.button("Settings")
			ta.button("Check for updates")
			ta.until("the available update", func() bool { return ta.text("Update 9.9.9 available") })
			ta.button("Download")
			ta.until("the downloaded path", func() bool { return ta.text("Downloaded to /tmp/vfox-plus-update-1/" + c.want) })
		})
	}
	t.Run("none of its kind", func(t *testing.T) {
		release.Assets = release.Assets[2:] // Only the .deb.
		platformAsset = func(release update.Release) (update.Asset, bool) {
			return update.PlatformAsset(release, "linux", "amd64", update.FromSnap)
		}
		ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
		ta.start()
		ta.button("Settings")
		ta.button("Check for updates")
		ta.until("the available update", func() bool { return ta.text("Update 9.9.9 available") })
		if _, ok := ta.find(kit.RoleButton, "Download"); ok {
			t.Error("the .deb is offered to a snap")
		}
		if _, ok := ta.find(kit.RoleButton, "Open releases"); !ok {
			t.Error("the page of the release is not offered")
		}
	})
}

// A download of an update shows how far it has come, and can be cancelled, which is no failure.
func TestADownloadOfAnUpdateShowsItsProgressAndCanBeCancelled(t *testing.T) {
	oldCheck, oldDownload, oldAsset := checkRelease, downloadRelease, platformAsset
	defer func() { checkRelease, downloadRelease, platformAsset = oldCheck, oldDownload, oldAsset }()
	platformAsset = func(release update.Release) (update.Asset, bool) {
		return update.PlatformAsset(release, "linux", "amd64", update.FromDeb)
	}
	checkRelease = func(context.Context) (update.Release, error) {
		return update.Release{Tag: "v9.9.9", Assets: []update.Asset{{Name: "vfox-plus_9.9.9_amd64.deb", URL: "https://example.com/x.deb"}}}, nil
	}
	ended := make(chan error, 1)
	downloadRelease = func(ctx context.Context, _ update.Asset, _ string, progress func(float64)) (string, error) {
		progress(0.42)
		<-ctx.Done()
		ended <- ctx.Err()
		return "", ctx.Err()
	}
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Settings")
	ta.button("Check for updates")
	ta.until("the available update", func() bool { return ta.text("Update 9.9.9 available") })
	ta.button("Download")
	ta.until("the progress", func() bool { return ta.shows("42%") })
	ta.button("Cancel")
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the download ended with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the download goes on")
	}
	ta.until("the choice to download again", func() bool { _, ok := ta.find(kit.RoleButton, "Download"); return ok })
	if ta.shows("context canceled") {
		t.Errorf("a cancelled download is said to have failed: %q", ta.texts())
	}
}
