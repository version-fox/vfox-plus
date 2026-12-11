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

package prepare

import (
	"bytes"
	"image/png"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/golicenses"
)

func TestParseArgs(t *testing.T) {
	cfg, err := parseArgs(nil)
	if err != nil {
		t.Fatalf("parseArgs(nil): %v", err)
	}
	if cfg.assets != "" || cfg.root != "" {
		t.Errorf("defaults = %+v, want empty", cfg)
	}

	cfg, err = parseArgs([]string{"--assets", "/a", "--root", "/r"})
	if err != nil {
		t.Fatalf("parseArgs flags: %v", err)
	}
	if cfg.assets != "/a" || cfg.root != "/r" {
		t.Errorf("parsed = %+v, want assets=/a root=/r", cfg)
	}

	if _, err := parseArgs([]string{"extra"}); err == nil {
		t.Error("parseArgs(positional) = nil, want usage error")
	}
}

func TestResolveAssetsDir(t *testing.T) {
	if got := resolveAssetsDir("/flag", "/root"); got != "/flag" {
		t.Errorf("flag = %q, want /flag", got)
	}
	want := filepath.Join("/root", "assets")
	if got := resolveAssetsDir("", "/root"); got != want {
		t.Errorf("default = %q, want %q", got, want)
	}
}

func TestCopyFiles(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	for name, content := range map[string]string{"add.svg": "<svg/>", "add-fill.svg": "<svg fill/>", "LICENSE": "license"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(content), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFiles(src, "*.svg", dst); err != nil {
		t.Fatalf("copyFiles: %v", err)
	}
	entries, err := os.ReadDir(dst)
	if err != nil || len(entries) != 2 {
		t.Fatalf("copied %v (%v), want the two SVGs and not the LICENSE", entries, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dst, "add-fill.svg")); string(data) != "<svg fill/>" {
		t.Errorf("add-fill.svg = %q", data)
	}
	if err := copyFiles(src, "*.arb", dst); err == nil {
		t.Error("copyFiles of nothing = nil, want an error: an empty directory would fail the embedding later")
	}
}

func TestWriteTrayIcon(t *testing.T) {
	output := filepath.Join(t.TempDir(), "tray.png")
	if err := writeTrayIcon(output); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the tray icon is not a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != trayIconSize || b.Dy() != trayIconSize {
		t.Errorf("the tray icon is %v, want %d by %d", b, trayIconSize, trayIconSize)
	}
	if _, _, _, a := img.At(trayIconSize/2, trayIconSize/2).RGBA(); a != 0xFFFF {
		t.Error("the middle of the tray icon is not opaque: the fox is not there")
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("the corner of the tray icon is not transparent: there is a plate")
	}
	if err := writeTrayIcon(filepath.Join(t.TempDir(), "missing", "tray.png")); err == nil {
		t.Error("writeTrayIcon into a directory that is not there = nil, want an error")
	}
}

func TestWriteLicenses(t *testing.T) {
	dir := t.TempDir()
	notice := filepath.Join(dir, "NOTICE.txt")
	license := filepath.Join(dir, "LICENSE")
	output := filepath.Join(dir, "assets", "licenses.txt")
	if err := os.WriteFile(notice, []byte("mygo notices\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(license, []byte("Apache License text"), 0o666); err != nil {
		t.Fatal(err)
	}
	source := iconSource{Package: "@iconify-json/material-symbols", Version: "1.2.97"}
	if err := writeLicenses(notice, license, source, output); err != nil {
		t.Fatalf("writeLicenses: %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.HasPrefix(text, "mygo notices\n") {
		t.Errorf("licenses do not start with NOTICE.txt:\n%s", text)
	}
	for _, want := range []string{"Material Symbols Rounded (the icons)", "@iconify-json/material-symbols 1.2.97", "https://github.com/google/material-design-icons"} {
		if !strings.Contains(text, want) {
			t.Errorf("licenses miss %q:\n%s", want, text)
		}
	}
	if !strings.HasSuffix(text, "Apache License text\n") {
		t.Errorf("licenses do not end with the license text and a newline: %q", text)
	}
}

// Run collects the assets of a mygo module from a repository of the shape of this
// one, with the icons from a registry that serves the tarball of the manifest.
func TestRunCollectsTheAssets(t *testing.T) {
	data := packageOf(t, fakeIcons)
	source := sourceOf(data)
	server, requests := registry(t, source, func(_ int32, w http.ResponseWriter) { _, _ = w.Write(data) })

	repo := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		file := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	write("mygo/go.mod", "module github.com/version-fox/vfox-plus/mygo\n\ngo 1.27\n")
	write("mygo/NOTICE.txt", "notices\n")
	write("LICENSE", "Apache License text\n")
	write("shared/i18n/app_en.arb", "{}")
	write("shared/profile/plugins/testsdk.json", `{"schema": 2, "plugin": "testsdk"}`)
	write("shared/icons.json", `{"source": {"package": "`+source.Package+`", "version": "`+source.Version+`", "sha512": "`+source.SHA512+`"},
		"icons": {"home": "home", "folder": "folder_open"}}`)
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("VFOX_PLUS_ICONS", cache)
	t.Setenv("VFOX_PLUS_NPM_REGISTRY", server.URL)
	t.Setenv("MYGO_SKIP_LICENSES", "1")

	// --fetch only fills the cache.
	if err := Run([]string{"--fetch", "--root", filepath.Join(repo, "mygo")}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "material-symbols-1.2.97.tgz")); err != nil {
		t.Errorf("--fetch left nothing in the cache: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "mygo", "assets")); err == nil {
		t.Error("--fetch made the assets")
	}

	// Without the network, the rest follows from the cache.
	server.Close()
	if err := Run([]string{"--root", filepath.Join(repo, "mygo")}); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Errorf("%d requests", requests.Load())
	}
	for _, name := range []string{"icons/home.svg", "icons/home-fill.svg", "icons/folder_open.svg", "icons/folder_open-fill.svg", "icons.json", "i18n/app_en.arb", "profiles/testsdk.json", "tray.png", "licenses.txt"} {
		if _, err := os.Stat(filepath.Join(repo, "mygo", "assets", filepath.FromSlash(name))); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	licenses, _ := os.ReadFile(filepath.Join(repo, "mygo", "assets", "licenses.txt"))
	if !strings.Contains(string(licenses), "Apache License text") || !strings.HasPrefix(string(licenses), "notices\n") {
		t.Errorf("licenses: %q", licenses)
	}
}

// mitLicense is the text of the MIT license, which the classifier recognises.
const mitLicense = `Copyright 2020 Google Inc.

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.`

// The licenses are collected for every build that ships, not for the one of the host: what the Windows program and
// the phone app compile in is not what the Linux program does, and the notices that every build embeds list them all.
func TestRunCollectsTheLicensesOfEveryBuild(t *testing.T) {
	data := packageOf(t, fakeIcons)
	source := sourceOf(data)
	server, _ := registry(t, source, func(_ int32, w http.ResponseWriter) { _, _ = w.Write(data) })

	repo := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		file := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	// A mygo module whose three dependencies are reached by the desktop program, by its Windows files only, and by
	// the phone app only.
	write("mygo/go.mod", `module github.com/version-fox/vfox-plus/mygo

go 1.21

require (
	example.com/common v0.0.0
	example.com/onwindows v0.0.0
	example.com/onphone v0.0.0
)

replace example.com/common => ../deps/common

replace example.com/onwindows => ../deps/onwindows

replace example.com/onphone => ../deps/onphone
`)
	write("mygo/main.go", "package main\n\nimport _ \"example.com/common\"\n\nfunc main() {}\n")
	write("mygo/only_windows.go", "package main\n\nimport _ \"example.com/onwindows\"\n")
	write("mygo/phone/main.go", "package main\n\nimport _ \"example.com/onphone\"\n\nfunc main() {}\n")
	for _, name := range []string{"common", "onwindows", "onphone"} {
		write("deps/"+name+"/go.mod", "module example.com/"+name+"\n\ngo 1.21\n")
		write("deps/"+name+"/LICENSE", mitLicense)
		write("deps/"+name+"/"+name+".go", "package "+name+"\n")
	}
	write("mygo/NOTICE.txt", "notices\n")
	write("LICENSE", "Apache License text\n")
	write("shared/i18n/app_en.arb", "{}")
	write("shared/profile/plugins/testsdk.json", `{"schema": 2, "plugin": "testsdk"}`)
	write("shared/icons.json", `{"source": {"package": "`+source.Package+`", "version": "`+source.Version+`", "sha512": "`+source.SHA512+`"},
		"icons": {"home": "home", "folder": "folder_open"}}`)
	t.Setenv("VFOX_PLUS_ICONS", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("VFOX_PLUS_NPM_REGISTRY", server.URL)
	t.Setenv("MYGO_SKIP_LICENSES", "")
	for name, value := range map[string]string{"GOFLAGS": "", "GOWORK": "off", "GOPROXY": "off"} {
		t.Setenv(name, value)
	}

	if err := Run([]string{"--root", filepath.Join(repo, "mygo")}); err != nil {
		t.Fatal(err)
	}
	licenses, err := os.ReadFile(filepath.Join(repo, "mygo", "assets", "licenses.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"example.com/common@v0.0.0 (MIT)", "example.com/onwindows@v0.0.0 (MIT)", "example.com/onphone@v0.0.0 (MIT)"} {
		if strings.Count(string(licenses), want) != 1 {
			t.Errorf("licenses.txt has %q %d times, want once:\n%.2000s", want, strings.Count(string(licenses), want), licenses)
		}
	}
}

// The builds that the licenses are collected for are those that the release makes: the Linux and the Windows
// programs in each architecture that the workflow builds, and the phone app for each ABI that mygo builds it for.
// A build that the workflow adds is one whose modules the gate would not look at, so this fails until it is listed.
func TestTheLicensesAreCollectedForEveryBuildThatTheReleaseMakes(t *testing.T) {
	for _, spec := range licenseTargets {
		if _, err := golicenses.ParseTarget(spec); err != nil {
			t.Errorf("licenseTargets: %v", err)
		}
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(data)

	// `vfxtool build` without --goos builds for the runner, a Linux machine of x86-64.
	builds := map[string]bool{"linux/amd64": true}
	for _, match := range regexp.MustCompile(`\bbuild\b[^\n]*--goos (\w+) --goarch (\w+)`).FindAllStringSubmatch(workflow, -1) {
		builds[match[1]+"/"+match[2]] = true
	}
	for _, want := range []string{"linux/arm64", "windows/amd64", "windows/arm64"} {
		if !builds[want] {
			t.Errorf("the release workflow does not build the desktop program for %s, as this test reads it: found %v", want, slices.Sorted(maps.Keys(builds)))
		}
	}
	for build := range builds {
		if !slices.Contains(licenseTargets, build) {
			t.Errorf("the release builds the desktop program for %s, and the licenses are not collected for it: add it to licenseTargets", build)
		}
	}

	// `mygo build -platform android` builds every ABI, `-platform android/amd64` one.
	phone := regexp.MustCompile(`-platform android(?:/(\w+))?`).FindAllStringSubmatch(workflow, -1)
	if len(phone) == 0 {
		t.Error("the release workflow builds no phone app, as this test reads it")
	}
	for _, match := range phone {
		abis := []string{"arm64", "arm", "amd64"}
		if match[1] != "" {
			abis = []string{match[1]}
		}
		for _, abi := range abis {
			if want := "./phone:android/" + abi; !slices.Contains(licenseTargets, want) {
				t.Errorf("the release builds the phone app for android/%s, and the licenses are not collected for it: add %s to licenseTargets", abi, want)
			}
		}
	}
}

// The root of mygo is found from below it, from the root of the repository and from the module of the tooling, which
// declares another module.
func TestLocateMygoRoot(t *testing.T) {
	tmp := t.TempDir()
	mygo := filepath.Join(tmp, "mygo")
	if err := os.MkdirAll(mygo, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mygo, "go.mod"), []byte("module github.com/version-fox/vfox-plus/mygo\n\ngo 1.27.1\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	// A tooling checkout next to mygo must not be mistaken for mygo.
	tooling := filepath.Join(tmp, "shared", "tooling")
	if err := os.MkdirAll(tooling, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tooling, "go.mod"), []byte("module github.com/version-fox/vfox-plus/shared/tooling\n\ngo 1.27.1\n"), 0o666); err != nil {
		t.Fatal(err)
	}

	if got, ok := locateMygoRoot(tooling); !ok || got != mygo {
		t.Errorf("locateMygoRoot(tooling) = %q, %v; want %q, true", got, ok, mygo)
	}
	if got, ok := locateMygoRoot(mygo); !ok || got != mygo {
		t.Errorf("locateMygoRoot(mygo) = %q, %v; want %q, true", got, ok, mygo)
	}
	if _, ok := locateMygoRoot(t.TempDir()); ok {
		t.Error("locateMygoRoot(empty) = true, want false")
	}
}

// --root names the module, which must be mygo; without it, the module is found from the current directory up.
func TestResolveRoot(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mygo := filepath.Join(tmp, "mygo")
	docs := filepath.Join(tmp, "docs", "en")
	for _, dir := range []string{mygo, docs} {
		if err := os.MkdirAll(dir, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(mygo, "go.mod"), []byte("module github.com/version-fox/vfox-plus/mygo\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveRoot(mygo); err != nil || got != mygo {
		t.Errorf("ResolveRoot(%q) = %q, %v", mygo, got, err)
	}
	if got, err := ResolveRoot(tmp); err == nil || !strings.Contains(err.Error(), "--root") {
		t.Errorf("ResolveRoot of a folder without the module = %q, %v", got, err)
	}
	t.Chdir(docs)
	if got, err := ResolveRoot(""); err != nil || got != mygo {
		t.Errorf("ResolveRoot from %s = %q, %v", docs, got, err)
	}
}
