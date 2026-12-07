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

// Package vfoxinstall installs the vfox command line tool of the latest release
// into the folder of the user, on a machine that has none: it picks the archive
// of the release for the machine, downloads it, checks it against the SHA-256
// that GitHub publishes for it, and takes the program out of it, which an
// environment then writes where its user's programs go. It runs nothing of the
// release and needs no administrator (see
// docs/en/dev/vfox-cli-contract.md#installing-vfox).
package vfoxinstall

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// Repository is the GitHub repository of vfox, and LatestAPI the endpoint of its
// newest release.
const (
	Repository = "version-fox/vfox"
	LatestAPI  = "https://api.github.com/repos/" + Repository + "/releases/latest"
)

// maxProgram is the largest program that is taken out of an archive: vfox is a
// program of about 15 MB.
const maxProgram = 200 << 20

// ErrUnsupportedPlatform reports a machine that vfox publishes no archive for.
var ErrUnsupportedPlatform = errors.New("vfox publishes no release for this machine")

// architectures are the names that vfox gives the architectures of GOARCH.
var architectures = map[string]string{
	"386": "i386", "amd64": "x86_64", "arm": "armv7", "arm64": "aarch64", "loong64": "loong64",
}

// AssetName is the name of the archive of the release version for a machine of
// goos and goarch, as GOOS and GOARCH name them.
func AssetName(version, goos, goarch string) (string, error) {
	system, extension := goos, ".tar.gz"
	arch := architectures[goarch]
	switch goos {
	case "linux":
	case "darwin":
		system = "macos"
		if goarch != "amd64" && goarch != "arm64" {
			arch = ""
		}
	case "windows":
		extension = ".zip"
		if goarch != "386" && goarch != "amd64" && goarch != "arm64" {
			arch = ""
		}
	default:
		arch = ""
	}
	if arch == "" {
		return "", fmt.Errorf("%w: %s/%s", ErrUnsupportedPlatform, goos, goarch)
	}
	return "vfox_" + version + "_" + system + "_" + arch + extension, nil
}

// Directory is the folder of the user that vfox is installed into on a machine of
// goos with environment: `~/.local/bin`, or `%LOCALAPPDATA%\Programs\vfox` on
// Windows, both of which the application searches for vfox. It is written as the
// machine writes paths.
func Directory(goos string, environment map[string]string) (string, error) {
	if goos == "windows" {
		for name, value := range environment {
			if strings.EqualFold(name, "LOCALAPPDATA") && value != "" {
				return strings.TrimRight(value, `\/`) + `\Programs\vfox`, nil
			}
		}
		return "", errors.New("the folder of the local data of the user is not known (LOCALAPPDATA)")
	}
	home := environment["HOME"]
	if !strings.HasPrefix(home, "/") {
		return "", errors.New("the home folder of the user is not known (HOME)")
	}
	return strings.TrimRight(home, "/") + "/.local/bin", nil
}

// Release is a release of vfox, and its archive for a machine.
type Release struct {
	// Tag is that of the release, such as v1.1.0, Version its version, such as
	// 1.1.0, and Page its page on GitHub.
	Tag, Version, Page string
	// Asset is the archive for the machine.
	Asset update.Asset
}

// Pick takes the archive for a machine of goos and goarch from a release of
// vfox, which must be one that the application supports.
func Pick(release update.Release, goos, goarch string) (Release, error) {
	version := release.Version()
	if !vfox.IsSupportedVersion(version) {
		return Release{}, fmt.Errorf("the latest release, vfox %s, is older than vfox %s, which vfox+ needs", version, vfox.MinimumVfoxVersion)
	}
	name, err := AssetName(version, goos, goarch)
	if err != nil {
		return Release{}, err
	}
	for _, asset := range release.Assets {
		if asset.Name == name {
			if !strings.HasPrefix(asset.Digest, "sha256:") {
				return Release{}, fmt.Errorf("GitHub publishes no SHA-256 for %s, so it is not installed", name)
			}
			return Release{Tag: release.Tag, Version: version, Page: release.Page, Asset: asset}, nil
		}
	}
	return Release{}, fmt.Errorf("%w: the release %s has no %s", ErrUnsupportedPlatform, release.Tag, name)
}

// Extract takes the program of vfox out of the archive at path, a .tar.gz or a
// .zip of a release for a machine of goos.
func Extract(path, goos string) ([]byte, error) {
	program := vfox.ExecutableName(goos)
	// The archives hold a folder of their name with the program and its documents.
	wanted := func(name string) bool {
		name = strings.TrimPrefix(name, "./")
		_, file, nested := strings.Cut(name, "/")
		return name == program || nested && file == program
	}
	if goos == "windows" {
		archive, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = archive.Close() }()
		for _, file := range archive.File {
			if !file.Mode().IsRegular() || !wanted(file.Name) {
				continue
			}
			content, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = content.Close() }()
			return readProgram(content)
		}
		return nil, fmt.Errorf("the archive holds no %s", program)
	}
	file, err := os.Open(path) //nolint:gosec // The archive that was downloaded and checked.
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	archive := tar.NewReader(compressed)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("the archive holds no %s", program)
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && wanted(header.Name) {
			return readProgram(archive)
		}
	}
}

func readProgram(reader io.Reader) ([]byte, error) {
	var content bytes.Buffer
	n, err := io.Copy(&content, io.LimitReader(reader, maxProgram+1))
	if err != nil {
		return nil, err
	}
	if n > maxProgram {
		return nil, errors.New("the program in the archive is larger than vfox is")
	}
	return content.Bytes(), nil
}

// The ways to install vfox in a terminal (Command.ID).
const (
	// WayScript is the install script of vfox, which installs into the folder of the user.
	WayScript   = "script"
	WayHomebrew = "homebrew"
	WayScoop    = "scoop"
	WayWinget   = "winget"
	WayApt      = "apt"
	WayDnf      = "dnf"
	WayYum      = "yum"
	WayAUR      = "aur"
)

// Command is a way to install vfox that the person runs in a terminal of the machine:
// the install script of vfox, or a package manager.
type Command struct {
	// ID names the way, as the Way constants do: the same on every machine.
	ID string
	// Manager is what it is called, such as winget or Homebrew; the install script
	// has the name that the interface gives it.
	Manager string
	// Script is what runs there, one command to a line.
	Script string
	// Administrator reports that the way needs an administrator: sudo, or the
	// approval of one on Windows, where the package of WinGet installs for the
	// machine and elevates itself.
	Administrator bool
	// Unsigned reports that the repository of vfox that the commands add signs no
	// packages, which the person should know.
	Unsigned bool
	// Mirrored reports that the script and what it downloads come through the update
	// mirror of the settings, which is trusted with them.
	Mirrored bool
	// MirrorLeftOut reports that the settings have an update mirror that the script
	// does not go through, as it is not an https address: the script and what it
	// downloads come from GitHub, which the person who set the mirror is told.
	MirrorLeftOut bool
}

// Options are what the commands depend on besides the programs that a machine has.
type Options struct {
	// Release is the release that the person is shown, whose tag and version the
	// install script is given.
	Release Release
	// Mirror is the prefix of the update mirror of the settings, such as
	// https://gh-proxy.org/; none where it is empty. The install script goes through
	// it only where it is an https address.
	Mirror string
	// Root reports that the commands of the machine run as root, which needs no sudo.
	Root bool
}

// programs are the programs that the ways need, by operating system: the package
// managers of the documentation of vfox (https://vfox.dev/guides/quick-start.html),
// and what its install script needs.
var programs = map[string][]string{
	"windows": {"winget", "scoop"},
	"darwin":  {"brew", "bash", "curl", "wget"},
	"linux":   {"brew", "bash", "curl", "wget", "apt-get", "dnf", "yum", "yay", "paru"},
}

// Programs are the programs that Commands asks about, by operating system.
func Programs(goos string) []string { return slices.Clone(programs[goos]) }

// InstallScript is where the install script of the release with the tag is, which
// the tag fixes: the one of main can change under a person who pipes it into bash.
// The script of v1.1.0 has the options --user, --version and
// --vfox-installer-github-base-url that the commands use.
func InstallScript(tag string) string {
	return "https://raw.githubusercontent.com/" + Repository + "/" + tag + "/install.sh"
}

// Commands are the ways to install vfox in a terminal of a machine of goos, which has
// the programs that has tells of: those that need no administrator first, then
// those that do (see Command.Administrator).
func Commands(goos string, has func(program string) bool, options Options) []Command {
	var found []Command
	unix := goos == "linux" || goos == "darwin"
	if unix {
		if script, ok := scriptCommand(has, options); ok {
			found = append(found, script)
		}
		if has("brew") {
			found = append(found, Command{ID: WayHomebrew, Manager: "Homebrew", Script: "brew install vfox"})
		}
	}
	if goos == "windows" {
		if has("scoop") {
			found = append(found, Command{ID: WayScoop, Manager: "Scoop", Script: "scoop install vfox"})
		}
		if has("winget") {
			found = append(found, Command{
				ID: WayWinget, Manager: "winget", Administrator: true, Script: "winget install --id version-fox.vfox -e",
			})
		}
	}
	if goos != "linux" {
		return found
	}
	sudo := "sudo "
	if options.Root {
		sudo = ""
	}
	if has("apt-get") {
		found = append(found, Command{ID: WayApt, Manager: "apt", Administrator: true, Unsigned: true, Script: `echo "deb [trusted=yes lang=none] https://apt.fury.io/versionfox/ /" | ` + sudo + `tee /etc/apt/sources.list.d/versionfox.list
` + sudo + `apt-get update
` + sudo + `apt-get install vfox`})
	}
	for _, manager := range []string{"dnf", "yum"} {
		if has(manager) {
			found = append(found, Command{ID: manager, Manager: manager, Administrator: true, Unsigned: true,
				Script: `printf '[vfox]\nname=VersionFox Repo\nbaseurl=https://yum.fury.io/versionfox/\nenabled=1\ngpgcheck=0\n' | ` + sudo + `tee /etc/yum.repos.d/versionfox.repo
` + sudo + manager + ` install vfox`})
			break
		}
	}
	// The helpers of the AUR refuse to run as root.
	if !options.Root {
		for _, helper := range []string{"yay", "paru"} {
			if has(helper) {
				found = append(found, Command{ID: WayAUR, Manager: "AUR", Administrator: true, Script: helper + " -S vfox-bin"})
				break
			}
		}
	}
	return found
}

// scriptCommand is the install script of vfox, run with --user, which installs
// into ~/.local/bin as the application does and needs no administrator, in the
// version that the person is shown. It downloads into the folder that it runs in,
// so it runs in a new one. A mirror is told both where the script is and where it
// downloads from, as vfox documents it, when it is an https address (see
// mirrorPrefix), and is left out otherwise, which the command says; the script
// checks no digest of the download, which the application does.
func scriptCommand(has func(program string) bool, options Options) (Command, bool) {
	var fetch string
	switch {
	case !has("bash"):
		return Command{}, false
	case has("curl"):
		fetch = "curl -sSL"
	case has("wget"):
		fetch = "wget -qO-"
	default:
		return Command{}, false
	}
	tag, version := options.Release.Tag, options.Release.Version
	if !safeWord(tag) || !safeWord(version) {
		return Command{}, false
	}
	source, github, arguments := InstallScript(tag), "https://github.com", "--user --version "+version
	mirror, mirrored := mirrorPrefix(options.Mirror)
	if mirrored {
		source = update.MirrorURL(mirror, source)
		arguments += " --vfox-installer-github-base-url=" + quote(update.MirrorURL(mirror, github))
	}
	return Command{
		ID: WayScript, Manager: "install script", Mirrored: mirrored,
		MirrorLeftOut: !mirrored && strings.TrimSpace(options.Mirror) != "",
		Script:        `(cd "$(mktemp -d)" && ` + fetch + " " + quote(source) + " | bash -s -- " + arguments + ")",
	}, true
}

// mirrorPrefix is the prefix of the update mirror of the settings as the script takes
// it: an https address without a space or a control character, its scheme written
// as https whatever case the settings give it, as a scheme has none; none otherwise.
// What the script is given is piped into bash as it is and checked by no digest, so
// it is not fetched over a channel that anyone on the path can change: a mirror at an
// http address, which the settings accept for the downloads that the application
// checks by their digest, is as no mirror here, and the command goes to GitHub.
func mirrorPrefix(prefix string) (string, bool) {
	prefix = strings.TrimSpace(prefix)
	scheme, rest, found := strings.Cut(prefix, "://")
	if !found || !strings.EqualFold(scheme, "https") || rest == "" ||
		strings.ContainsFunc(prefix, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", false
	}
	return "https://" + rest, true
}

// safeWord reports whether word is a tag or a version that goes into an address and
// onto a command line as it is.
func safeWord(word string) bool {
	return word != "" && !strings.ContainsFunc(word, func(r rune) bool { return !plain(r, "._-+") })
}

// quote is word as one word of a shell: as it is where it has only characters that
// need no quotes, in single quotes otherwise.
func quote(word string) string {
	if word != "" && !strings.ContainsFunc(word, func(r rune) bool { return !plain(r, "@%+=:,./_-") }) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// plain reports whether r is an ASCII letter or digit, or one of the characters of extra.
func plain(r rune, extra string) bool {
	return r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(extra, r))
}
