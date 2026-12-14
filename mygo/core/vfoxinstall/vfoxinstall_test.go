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

package vfoxinstall_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/core/vfoxinstall"
)

// The names are those of the archives of vfox 1.1.0.
func TestAssetName(t *testing.T) {
	for _, c := range []struct{ goos, goarch, want string }{
		{"linux", "amd64", "vfox_1.1.0_linux_x86_64.tar.gz"},
		{"linux", "arm64", "vfox_1.1.0_linux_aarch64.tar.gz"},
		{"linux", "arm", "vfox_1.1.0_linux_armv7.tar.gz"},
		{"linux", "386", "vfox_1.1.0_linux_i386.tar.gz"},
		{"linux", "loong64", "vfox_1.1.0_linux_loong64.tar.gz"},
		{"darwin", "arm64", "vfox_1.1.0_macos_aarch64.tar.gz"},
		{"darwin", "amd64", "vfox_1.1.0_macos_x86_64.tar.gz"},
		{"windows", "amd64", "vfox_1.1.0_windows_x86_64.zip"},
		{"windows", "arm64", "vfox_1.1.0_windows_aarch64.zip"},
		{"windows", "386", "vfox_1.1.0_windows_i386.zip"},
		{"windows", "arm", ""},
		{"darwin", "386", ""},
		{"linux", "riscv64", ""},
		{"freebsd", "amd64", ""},
	} {
		got, err := vfoxinstall.AssetName("1.1.0", c.goos, c.goarch)
		if got != c.want || (err == nil) != (c.want != "") || err != nil && !errors.Is(err, vfoxinstall.ErrUnsupportedPlatform) {
			t.Errorf("%s/%s: %q %v, want %q", c.goos, c.goarch, got, err, c.want)
		}
	}
}

func TestDirectory(t *testing.T) {
	for _, c := range []struct {
		goos        string
		environment map[string]string
		want        string
	}{
		{"linux", map[string]string{"HOME": "/home/u/"}, "/home/u/.local/bin"},
		{"darwin", map[string]string{"HOME": "/Users/u"}, "/Users/u/.local/bin"},
		{"linux", map[string]string{"HOME": "u"}, ""},
		{"windows", map[string]string{"LocalAppData": `C:\Users\u\AppData\Local\`}, `C:\Users\u\AppData\Local\Programs\vfox`},
		{"windows", map[string]string{"HOME": "/home/u"}, ""},
	} {
		got, err := vfoxinstall.Directory(c.goos, c.environment)
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s %v: %q %v", c.goos, c.environment, got, err)
		}
	}
}

func TestPick(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	release := update.Release{Tag: "v1.2.0", Page: "https://github.com/version-fox/vfox/releases/tag/v1.2.0", Assets: []update.Asset{
		{Name: "vfox_1.2.0_linux_x86_64.tar.gz", Digest: digest},
		{Name: "vfox_1.2.0_linux_aarch64.tar.gz"},
	}}
	picked, err := vfoxinstall.Pick(release, "linux", "amd64")
	if err != nil || picked.Version != "1.2.0" || picked.Page != release.Page || picked.Asset.Name != "vfox_1.2.0_linux_x86_64.tar.gz" {
		t.Errorf("%+v %v", picked, err)
	}
	for _, c := range []struct {
		release update.Release
		arch    string
		want    string
	}{
		{release, "arm64", "SHA-256"},
		{release, "386", "has no"},
		{update.Release{Tag: "v1.0.9"}, "amd64", "older than"},
	} {
		if _, err := vfoxinstall.Pick(c.release, "linux", c.arch); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %s: %v", c.release.Tag, c.arch, err)
		}
	}
}

func tarball(t *testing.T, entries map[string]string) string {
	t.Helper()
	var packed bytes.Buffer
	compressed := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressed)
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range entries {
			if !yield(name) {
				return
			}
		}
	}) {
		content := entries[name]
		header := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if strings.HasSuffix(name, "/") {
			header = &tar.Header{Name: name, Mode: 0o755, Typeflag: tar.TypeDir}
		}
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "vfox.tar.gz")
	if err := os.WriteFile(path, packed.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func zipped(t *testing.T, entries map[string]string) string {
	t.Helper()
	var packed bytes.Buffer
	archive := zip.NewWriter(&packed)
	for name, content := range entries {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "vfox.zip")
	if err := os.WriteFile(path, packed.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtract(t *testing.T) {
	const folder = "vfox_1.1.0_linux_x86_64/"
	for _, path := range []string{
		tarball(t, map[string]string{folder: "", folder + "LICENSE": "l", folder + "completions/vfox": "no", folder + "vfox": "program"}),
		tarball(t, map[string]string{"./vfox": "program"}),
	} {
		if got, err := vfoxinstall.Extract(path, "linux"); err != nil || string(got) != "program" {
			t.Errorf("%q %v", got, err)
		}
	}
	if _, err := vfoxinstall.Extract(tarball(t, map[string]string{folder + "a/vfox": "deeper", folder + "vfox.md": "no"}), "linux"); err == nil {
		t.Error("an archive without the program is taken")
	}
	windows := zipped(t, map[string]string{"vfox_1.1.0_windows_x86_64/vfox.exe": "windows"})
	if got, err := vfoxinstall.Extract(windows, "windows"); err != nil || string(got) != "windows" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := vfoxinstall.Extract(windows, "linux"); err == nil {
		t.Error("a zip is read as a tarball")
	}
}

func has(programs ...string) func(string) bool {
	return func(program string) bool { return slices.Contains(programs, program) }
}

// release is the release that the commands are for.
var release = vfoxinstall.Release{Tag: "v1.1.0", Version: "1.1.0", Page: "https://github.com/version-fox/vfox/releases/tag/v1.1.0"}

func ids(commands []vfoxinstall.Command) string {
	var ids []string
	for _, c := range commands {
		ids = append(ids, c.ID)
	}
	return strings.Join(ids, " ")
}

// The ways that need no administrator come first, and those that do after them.
func TestTheWaysThatNeedNoAdministratorComeFirst(t *testing.T) {
	everything := []string{"winget", "scoop", "brew", "bash", "curl", "wget", "apt-get", "dnf", "yum", "yay", "paru"}
	for _, c := range []struct {
		goos     string
		programs []string
		want     string
	}{
		{"windows", everything, "scoop winget"},
		{"windows", []string{"winget", "brew"}, "winget"},
		{"darwin", everything, "script homebrew script-system"},
		{"darwin", []string{"brew", "apt-get"}, "homebrew"},
		{"linux", everything, "script homebrew script-system apt dnf aur"},
		{"linux", []string{"apt-get", "brew"}, "homebrew apt"},
		{"linux", []string{"apt-get", "bash", "curl"}, "script script-system apt"},
		{"linux", []string{"yum", "paru"}, "yum aur"},
		{"linux", []string{"dnf", "yum"}, "dnf"},
		{"linux", []string{"yum", "dnf"}, "dnf"},
		{"linux", nil, ""},
		{"freebsd", everything, ""},
	} {
		got := vfoxinstall.Commands(c.goos, has(c.programs...), vfoxinstall.Options{Release: release})
		if ids(got) != c.want {
			t.Errorf("%s %v: %q, want %q", c.goos, c.programs, ids(got), c.want)
		}
		// No way that needs an administrator stands before one that does not, and an
		// unsigned repository is one that needs an administrator.
		administrator := false
		for _, command := range got {
			if administrator && !command.Administrator {
				t.Errorf("%s: %s comes after a way that needs an administrator", c.goos, command.ID)
			}
			administrator = administrator || command.Administrator
			if command.Unsigned && !command.Administrator || command.Manager == "" || command.Script == "" || command.ID == "" {
				t.Errorf("%s: %+v", c.goos, command)
			}
			if command.Unsigned != strings.Contains("apt yum dnf", command.ID) || command.Mirrored || command.MirrorLeftOut {
				t.Errorf("%s: unsigned %v, mirrored %v, mirror left out %v", command.ID, command.Unsigned, command.Mirrored, command.MirrorLeftOut)
			}
		}
	}
	// What needs no administrator: the script, Homebrew and Scoop; what does: WinGet,
	// whose package installs for the machine and elevates itself, apt, dnf, yum and the AUR.
	for id, administrator := range map[string]bool{
		"script": false, "homebrew": false, "scoop": false, "winget": true, "apt": true, "dnf": true, "yum": true, "aur": true,
	} {
		var found bool
		for _, goos := range []string{"windows", "linux"} {
			for _, command := range vfoxinstall.Commands(goos, has("winget", "scoop", "brew", "bash", "curl", "apt-get", "dnf", "yay"), vfoxinstall.Options{Release: release}) {
				if command.ID == id {
					found = true
					if command.Administrator != administrator {
						t.Errorf("%s: administrator %v", id, command.Administrator)
					}
				}
			}
		}
		if id != "yum" && !found {
			t.Errorf("no %s", id)
		}
	}
}

func TestTheCommandsOfThePackageManagers(t *testing.T) {
	options := vfoxinstall.Options{Release: release}
	onLinux := func(programs ...string) vfoxinstall.Command {
		return vfoxinstall.Commands("linux", has(programs...), options)[0]
	}
	if got := onLinux("brew"); got.Script != "brew install vfox" || got.Manager != "Homebrew" {
		t.Errorf("%+v", got)
	}
	apt := onLinux("apt-get")
	wantApt := `echo "deb [trusted=yes lang=none] https://apt.fury.io/versionfox/ /" | sudo tee /etc/apt/sources.list.d/versionfox.list
sudo apt-get update
sudo apt-get install vfox`
	if apt.Script != wantApt || !apt.Unsigned || !apt.Administrator {
		t.Errorf("%+v", apt)
	}
	yum := onLinux("yum")
	if !strings.HasSuffix(yum.Script, "sudo yum install vfox") || strings.Contains(yum.Script, "dnf") || yum.Manager != "yum" {
		t.Errorf("%q", yum.Script)
	}
	if got := onLinux("dnf"); !strings.HasSuffix(got.Script, "sudo dnf install vfox") || !strings.Contains(got.Script, "gpgcheck=0") {
		t.Errorf("%q", got.Script)
	}
	if paru := onLinux("paru"); paru.Script != "paru -S vfox-bin" || paru.Manager != "AUR" || !paru.Administrator {
		t.Errorf("%+v", paru)
	}
	if yay := onLinux("paru", "yay"); yay.Script != "yay -S vfox-bin" {
		t.Errorf("%q", yay.Script)
	}
	winget := vfoxinstall.Commands("windows", has("winget"), options)[0]
	if winget.Script != "winget install --id version-fox.vfox -e" || !winget.Administrator || winget.Unsigned {
		t.Errorf("%+v", winget)
	}
	if scoop := vfoxinstall.Commands("windows", has("scoop"), options)[0]; scoop.Script != "scoop install vfox" || scoop.Administrator {
		t.Errorf("%+v", scoop)
	}
	if got := vfoxinstall.Programs("linux"); !slices.Equal(got, []string{"brew", "bash", "curl", "wget", "apt-get", "dnf", "yum", "yay", "paru"}) {
		t.Errorf("%q", got)
	}
	if got := vfoxinstall.Programs("darwin"); !slices.Equal(got, []string{"brew", "bash", "curl", "wget"}) {
		t.Errorf("%q", got)
	}
	if got := vfoxinstall.Programs("windows"); !slices.Equal(got, []string{"winget", "scoop"}) {
		t.Errorf("%q", got)
	}
	// What the caller gets is its own.
	vfoxinstall.Programs("linux")[0] = "changed"
	if vfoxinstall.Programs("linux")[0] != "brew" {
		t.Error("the list of programs changes")
	}
}

// Where the commands of the machine run as root, nothing needs sudo, and the AUR is
// left out, whose helpers refuse to run as root.
func TestTheCommandsOfARootThatNeedNoSudo(t *testing.T) {
	got := vfoxinstall.Commands("linux", has("apt-get", "dnf", "yay", "bash", "curl"), vfoxinstall.Options{Release: release, Root: true})
	if ids(got) != "script script-system apt dnf" {
		t.Fatalf("%q", ids(got))
	}
	for _, command := range got {
		if strings.Contains(command.Script, "sudo") {
			t.Errorf("%s: %q", command.ID, command.Script)
		}
	}
	if want := "sudo"; !strings.Contains(vfoxinstall.Commands("linux", has("apt-get"), vfoxinstall.Options{Release: release})[0].Script, want) {
		t.Error("a user needs sudo")
	}
	if got[2].Script != `echo "deb [trusted=yes lang=none] https://apt.fury.io/versionfox/ /" | tee /etc/apt/sources.list.d/versionfox.list
apt-get update
apt-get install vfox` {
		t.Errorf("%q", got[2].Script)
	}
}

// The script of vfox installs into the folder of the user, as the application does, in
// the version that the person is shown, from the script of that release, which nothing
// changes after it.
func TestTheInstallScriptOfVfox(t *testing.T) {
	script := func(options vfoxinstall.Options, programs ...string) vfoxinstall.Command {
		t.Helper()
		got := vfoxinstall.Commands("linux", has(programs...), options)
		if len(got) == 0 || got[0].ID != vfoxinstall.WayScript {
			t.Fatalf("%v: %+v", programs, got)
		}
		return got[0]
	}
	const source = "https://raw.githubusercontent.com/version-fox/vfox/v1.1.0/install.sh"
	plain := script(vfoxinstall.Options{Release: release}, "bash", "curl", "wget")
	want := `(cd "$(mktemp -d)" && curl -sSL ` + source + ` | bash -s -- --user --version 1.1.0)`
	if plain.Script != want || plain.Administrator || plain.Unsigned || plain.Mirrored || plain.MirrorLeftOut || plain.Manager == "" {
		t.Errorf("got %+v, want %q", plain, want)
	}
	if got := vfoxinstall.InstallScript("v1.1.0"); got != source {
		t.Errorf("got %q", got)
	}
	// Another release is another script.
	newer := vfoxinstall.Release{Tag: "v1.2.3", Version: "1.2.3"}
	if got := script(vfoxinstall.Options{Release: newer}, "bash", "curl").Script; !strings.Contains(got, "/vfox/v1.2.3/install.sh | bash -s -- --user --version 1.2.3)") {
		t.Errorf("got %q", got)
	}
	// wget where there is no curl; none without either, or without bash, which the script wants.
	if got := script(vfoxinstall.Options{Release: release}, "bash", "wget").Script; !strings.HasPrefix(got, `(cd "$(mktemp -d)" && wget -qO- `+source+" | bash") {
		t.Errorf("got %q", got)
	}
	for _, programs := range [][]string{{"bash"}, {"curl", "wget"}, nil} {
		if got := vfoxinstall.Commands("linux", has(programs...), vfoxinstall.Options{Release: release}); len(got) != 0 {
			t.Errorf("%v: %+v", programs, got)
		}
	}
	// It is Unix's: nothing for Windows.
	if got := vfoxinstall.Commands("windows", has("bash", "curl"), vfoxinstall.Options{Release: release}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := vfoxinstall.Commands("darwin", has("bash", "curl"), vfoxinstall.Options{Release: release}); ids(got) != "script script-system" {
		t.Errorf("%+v", got)
	}
	// What cannot be an address or a word of a command is not given to a shell.
	for _, bad := range []vfoxinstall.Release{
		{}, {Tag: "v1", Version: ""}, {Tag: "", Version: "1.1.0"}, {Tag: "v1.1.0;rm -rf ~", Version: "1.1.0"},
		{Tag: "v1.1.0", Version: "1.1.0 $(x)"}, {Tag: "v1.1.0\n", Version: "1.1.0"}, {Tag: "v1.1.0", Version: "1.1.0'"},
	} {
		if got := vfoxinstall.Commands("linux", has("bash", "curl"), vfoxinstall.Options{Release: bad}); len(got) != 0 {
			t.Errorf("%+v: %+v", bad, got)
		}
	}
}

// With an update mirror, both the script and what it downloads come through it, as the
// quick start of vfox says it, when the mirror is an https address: the script is piped
// into bash as it is, so a channel that anyone on the path can change does not carry it.
// A mirror that the settings have and the script leaves out is said, so that the person
// who set it knows that the script comes from GitHub.
func TestTheInstallScriptThroughAMirror(t *testing.T) {
	for _, c := range []struct{ mirror, want string }{
		{
			"https://gh-proxy.org/",
			`(cd "$(mktemp -d)" && curl -sSL https://gh-proxy.org/https://raw.githubusercontent.com/version-fox/vfox/v1.1.0/install.sh | ` +
				`bash -s -- --user --version 1.1.0 --vfox-installer-github-base-url=https://gh-proxy.org/https://github.com)`,
		},
		// The prefix ends in a slash whether the settings say so or not.
		{" https://gh-proxy.org ", `https://gh-proxy.org/https://raw.githubusercontent.com/`},
		{"https://proxy.lan:8080/gh/", `curl -sSL https://proxy.lan:8080/gh/https://raw.githubusercontent.com/`},
		// A scheme has no case: an https address whose scheme is in capitals is one, and the command writes it as https.
		{"HTTPS://gh-proxy.org/", `curl -sSL https://gh-proxy.org/https://raw.githubusercontent.com/`},
		{"Https://gh-proxy.org/", `--vfox-installer-github-base-url=https://gh-proxy.org/https://github.com)`},
		// What a shell would take for more than a word is quoted.
		{"https://mirror.example/?u=", `curl -sSL 'https://mirror.example/?u=/https://raw.githubusercontent.com/version-fox/vfox/v1.1.0/install.sh' | `},
		{"https://m.example/a b", ""},
		{"https://m.example/it's", `'https://m.example/it'\''s/https://raw.githubusercontent.com/`},
		{"https://m.example/x;touch", `'https://m.example/x;touch/https://raw.githubusercontent.com/`},
		// None of these is a prefix of an address of the web.
		{"gh-proxy.org", ""}, {"ftp://gh-proxy.org/", ""}, {"https://", ""}, {"file:///tmp/", ""}, {"https://m.example/a\nb", ""},
		// No mirror, which the settings say with nothing or with blanks.
		{"", ""}, {"  ", ""},
		// A mirror at an http address is one of the settings, which serves the downloads that the application checks by their
		// digest, but it is not a channel for a script that runs unchecked: the command goes to GitHub, as with no mirror.
		{"http://proxy.lan:8080/gh/", ""}, {"http://gh-proxy.org/", ""}, {" http://gh-proxy.org ", ""}, {"HTTP://gh-proxy.org/", ""},
		{"http:/gh-proxy.org/", ""}, {"https:/gh-proxy.org/", ""},
	} {
		got := vfoxinstall.Commands("linux", has("bash", "curl"), vfoxinstall.Options{Release: release, Mirror: c.mirror})
		if len(got) != 2 {
			t.Fatalf("%q: %+v", c.mirror, got)
		}
		command := got[0]
		// Whatever the settings say, what is piped into bash is not fetched in the clear.
		if strings.Contains(strings.ToLower(command.Script), "http://") {
			t.Errorf("%q: the script is fetched over http: %q", c.mirror, command.Script)
		}
		if c.want == "" {
			// A mirror that is not one is as no mirror: the script of GitHub, which says that the mirror of the settings is
			// left out where they have one.
			plain := `(cd "$(mktemp -d)" && curl -sSL https://raw.githubusercontent.com/version-fox/vfox/v1.1.0/install.sh | bash -s -- --user --version 1.1.0)`
			set := strings.TrimSpace(c.mirror) != ""
			if command.Mirrored || command.Script != plain || command.MirrorLeftOut != set {
				t.Errorf("%q: %+v, want the mirror left out: %v", c.mirror, command, set)
			}
			continue
		}
		if !command.Mirrored || command.MirrorLeftOut || !strings.Contains(command.Script, c.want) {
			t.Errorf("%q: got %+v, want %q", c.mirror, command, c.want)
		}
	}
	// The mirror is the script's alone: the other ways do not say that it is left out.
	for _, command := range vfoxinstall.Commands("linux", has("bash", "curl", "brew", "apt-get", "dnf", "yay"),
		vfoxinstall.Options{Release: release, Mirror: "http://gh-proxy.org/"}) {
		if command.MirrorLeftOut != (command.ID == vfoxinstall.WayScript || command.ID == vfoxinstall.WayScriptSystem) || command.Mirrored {
			t.Errorf("%s: %+v", command.ID, command)
		}
	}
}

func TestPickKeepsTheTag(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	picked, err := vfoxinstall.Pick(update.Release{Tag: "v1.2.0", Assets: []update.Asset{{Name: "vfox_1.2.0_linux_x86_64.tar.gz", Digest: digest}}}, "linux", "amd64")
	if err != nil || picked.Tag != "v1.2.0" || picked.Version != "1.2.0" {
		t.Errorf("%+v %v", picked, err)
	}
}
