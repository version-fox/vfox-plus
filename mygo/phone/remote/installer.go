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

package remote

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

// Installer is where installing vfox in an environment stands, as GET
// /api/vfox/installer answers it.
type Installer struct {
	Vfox VfoxStatus `json:"vfox"`
	// Phase is one of the Install constants.
	Phase string `json:"phase"`
	// Plan is what would be installed, once known.
	Plan *InstallPlan `json:"plan,omitempty"`
	// Progress is the part of the release downloaded, from 0 to 1, nil where it
	// is not known.
	Progress *float64 `json:"progress,omitempty"`
	// Error is why planning or installing failed.
	Error string `json:"error,omitempty"`
}

// The phases of Installer.Phase.
const (
	InstallIdle        = "idle"
	InstallPlanning    = "planning"
	InstallPlanned     = "planned"
	InstallDownloading = "downloading"
	InstallWriting     = "writing"
	InstallDone        = "done"
	InstallFailed      = "failed"
)

// InstallPlan is the release of vfox that an install would put into an
// environment.
type InstallPlan struct {
	Version string `json:"version"`
	Page    string `json:"page"`
	// Path is where vfox goes, and Replaces whether a file is there already.
	Path     string `json:"path"`
	Replaces bool   `json:"replaces,omitempty"`
	// Commands are the other ways to install vfox, which a person runs in a terminal of
	// the environment: those that need no administrator first.
	Commands []PackageCommand `json:"commands"`
}

// PackageCommand is a way to install vfox in a terminal: the install script of vfox,
// or a package manager. ID names it (script, homebrew, scoop, winget, apt, dnf, yum or
// aur), which a computer with an older vfox+ does not say. Administrator reports a
// way that needs an administrator, Unsigned a repository of packages that nothing
// signs, Mirrored a script and a download that come through the update mirror of
// the settings, and MirrorLeftOut a script that comes from GitHub, as the update
// mirror of the settings is not an https address.
type PackageCommand struct {
	ID            string `json:"id,omitempty"`
	Manager       string `json:"manager"`
	Script        string `json:"script"`
	Administrator bool   `json:"administrator,omitempty"`
	Unsigned      bool   `json:"unsigned,omitempty"`
	Mirrored      bool   `json:"mirrored,omitempty"`
	MirrorLeftOut bool   `json:"mirrorLeftOut,omitempty"`
}

// InstallsVfox reports whether the computer installs vfox in the environment. It
// asks with HEAD /api/vfox/installer, which a computer that does answers with
// 405, without looking for a release; one with an older vfox+ answers 404.
func (c *Client) InstallsVfox(ctx context.Context) (bool, error) {
	err := c.exchange(ctx, http.MethodHead, "/api/vfox/installer", nil, nil, nil)
	var api *APIError
	switch {
	case errors.As(err, &api) && api.Status == http.StatusMethodNotAllowed:
		return true, nil
	case errors.Is(err, ErrNotFound):
		return false, nil
	}
	return err == nil, err
}

// Installer answers where installing vfox stands, after the computer has started
// to look for the latest release where nothing is planned (GET
// /api/vfox/installer). The "installer" events tell what changes.
func (c *Client) Installer(ctx context.Context) (Installer, error) {
	return result[Installer](ctx, c, http.MethodGet, "/api/vfox/installer", nil, nil)
}

// ReplanInstaller is Installer, with the computer looking for the latest release
// again (GET /api/vfox/installer?refresh=true).
func (c *Client) ReplanInstaller(ctx context.Context) (Installer, error) {
	return result[Installer](ctx, c, http.MethodGet, "/api/vfox/installer", url.Values{"refresh": {"true"}}, nil)
}

// ChooseInstaller has the computer plan the release of vfox of version in place of the latest, or the latest again for an
// empty version (GET /api/vfox/installer?version=); it fails where version cannot be one.
func (c *Client) ChooseInstaller(ctx context.Context, version string) (Installer, error) {
	return result[Installer](ctx, c, http.MethodGet, "/api/vfox/installer", url.Values{"version": {version}}, nil)
}

// installRequest installs the release planned, of Version.
type installRequest struct {
	Version string `json:"version"`
}

// InstallVfox has the computer install the release of vfox that it planned, which
// must be version (POST /api/vfox/installer); it fails with ErrConflict where no
// plan of that version waits for the install, such as after the computer planned
// another release.
func (c *Client) InstallVfox(ctx context.Context, version string) (Installer, error) {
	return result[Installer](ctx, c, http.MethodPost, "/api/vfox/installer", nil, installRequest{Version: version})
}
