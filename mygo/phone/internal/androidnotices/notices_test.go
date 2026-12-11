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

package androidnotices

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// listed are the libraries of the notices, by group:artifact, with their versions: its lines "  group:artifact version".
func listed(t *testing.T) map[string]string {
	t.Helper()
	libraries := map[string]string{}
	for _, match := range regexp.MustCompile(`(?m)^  ([A-Za-z0-9._-]+:[A-Za-z0-9._-]+) (\S+)$`).FindAllStringSubmatch(Text, -1) {
		if _, twice := libraries[match[1]]; twice {
			t.Errorf("the notices list %s twice", match[1])
		}
		libraries[match[1]] = match[2]
	}
	if len(libraries) == 0 {
		t.Fatal("the notices list no library")
	}
	return libraries
}

// goList runs go list for the phone app of Android and returns what it prints.
func goList(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list"}, args...)...) //nolint:gosec // The Go of the tests, with their arguments.
	cmd.Env = append(os.Environ(), "GOOS=android", "GOARCH=arm64", "CGO_ENABLED=1")
	out, err := cmd.Output()
	if err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) {
			t.Fatalf("go list %v: %v: %s", args, err, failed.Stderr)
		}
		t.Fatalf("go list %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// declared are the libraries that the host of mygo and the plugins that the app imports ask Gradle for, by group:artifact,
// with their versions, and the Kotlin standard library, which the Kotlin plugin of the project adds at its own version.
func declared(t *testing.T) map[string]string {
	t.Helper()
	host := filepath.Join(goList(t, "-m", "-f", "{{.Dir}}", "github.com/egoist/mygo"), "internal", "mobile", "android")
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(host, filepath.FromSlash(name))) //nolint:gosec // A file of the module of mygo.
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	libraries := map[string]string{}

	dependency := regexp.MustCompile(`^(?:implementation|api|runtimeOnly)\("([^":]+:[^":]+):([^"]+)"\)`)
	for _, module := range []string{"mygo", "app"} {
		for _, line := range strings.Split(read(module+"/build.gradle.kts"), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "implementation(") && !strings.HasPrefix(line, "api(") && !strings.HasPrefix(line, "runtimeOnly(") ||
				strings.HasPrefix(line, "implementation(project(") {
				continue
			}
			found := dependency.FindStringSubmatch(line)
			if found == nil {
				t.Errorf("%s/build.gradle.kts of mygo declares %s, which this test does not read: update it", module, line)
				continue
			}
			libraries[found[1]] = found[2]
		}
	}

	kotlin := regexp.MustCompile(`id\("org\.jetbrains\.kotlin\.android"\) version "([^"]+)"`).FindStringSubmatch(read("build.gradle.kts"))
	if kotlin == nil {
		t.Fatal("build.gradle.kts of mygo's Android project names no version of the Kotlin plugin")
	}
	libraries["org.jetbrains.kotlin:kotlin-stdlib"] = kotlin[1]

	// As mygo build reads them: mygo-plugin.json beside the packages that the app imports.
	plugins := 0
	for _, dir := range strings.Split(goList(t, "-deps", "-f", "{{if not .Standard}}{{.Dir}}{{end}}",
		"github.com/version-fox/vfox-plus/mygo/phone"), "\n") {
		data, err := os.ReadFile(filepath.Join(dir, "mygo-plugin.json")) //nolint:gosec // A file of a package that the app imports.
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		var plugin struct {
			Mobile struct {
				Android struct {
					Dependencies []string `json:"dependencies"`
				} `json:"android"`
			} `json:"mobile"`
		}
		if err := json.Unmarshal(data, &plugin); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		plugins++
		for _, coordinates := range plugin.Mobile.Android.Dependencies {
			at := strings.LastIndex(coordinates, ":")
			if at < 0 {
				t.Fatalf("%s: the dependency %q names no version", dir, coordinates)
			}
			libraries[coordinates[:at]] = coordinates[at+1:]
		}
	}
	if plugins == 0 {
		t.Fatal("go list found no plugin of the app: the test does not read them as mygo build does")
	}
	return libraries
}

// The notices list what Gradle is asked to build into the app, at the version that it is asked for. Gradle takes the newest
// version that anything in the graph asks for, so a version here that a library raises is that newer one: say so then.
func TestTheNoticesListWhatGradleIsAskedFor(t *testing.T) {
	libraries := listed(t)
	for library, version := range declared(t) {
		switch got, ok := libraries[library]; {
		case !ok:
			t.Errorf("the notices do not list %s %s, which the app is built with, nor what it depends on: see the package", library, version)
		case got != version:
			t.Errorf("the notices list %s %s, and the app is built with %s: see the package", library, got, version)
		}
	}
}

// A library under another license than the Apache License 2.0, or with a NOTICE file, has that text in the notices:
// libyuv is built into the native library of CameraX's image processing, whose POM names the BSD license for it.
func TestTheNoticesGiveTheTextsThatTheLibrariesAskFor(t *testing.T) {
	libraries := listed(t)
	for library, text := range map[string]string{
		"androidx.camera:camera-core":       "Copyright 2011 The LibYuv Project Authors. All rights reserved.",
		"org.checkerframework:checker-qual": "Copyright 2004-present by the Checker Framework developers",
		"jakarta.inject:jakarta.inject-api": "# Notices for Eclipse Jakarta Dependency Injection",
	} {
		if _, ok := libraries[library]; ok && !strings.Contains(Text, text) {
			t.Errorf("the notices list %s and lack its text, which has %q", library, text)
		}
	}
}

// apkVariable names the APK that TestTheNoticesListWhatTheAPKHolds reads: phone.yml sets it to the one that it builds.
const apkVariable = "VFOX_PLUS_APK"

// coordinates are the group and the artifact of a META-INF/<name>.version file of an APK: <group>_<artifact>, and
// kotlinx_coroutines_<part> for the coroutines of Kotlin, whose group is org.jetbrains.kotlinx.
func coordinates(name string) string {
	if rest, ok := strings.CutPrefix(name, "kotlinx_"); ok {
		return "org.jetbrains.kotlinx:kotlinx-" + strings.ReplaceAll(rest, "_", "-")
	}
	group, artifact, _ := strings.Cut(name, "_")
	return group + ":" + artifact
}

// The APK names in META-INF the libraries of AndroidX, Material, Dagger and the coroutines that Gradle built into it, with
// their versions: each is on the list, at that version. It is the check of the graph that Gradle resolved, which a
// declaration does not give.
func TestTheNoticesListWhatTheAPKHolds(t *testing.T) {
	path := os.Getenv(apkVariable)
	if path == "" {
		t.Skip(apkVariable + " names no APK")
	}
	apk, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = apk.Close() }()
	libraries := listed(t)
	named := 0
	for _, file := range apk.File {
		name, inside := strings.CutPrefix(file.Name, "META-INF/")
		name, versioned := strings.CutSuffix(name, ".version")
		if !inside || !versioned || strings.Contains(name, "/") {
			continue
		}
		named++
		library := coordinates(name)
		listedVersion, ok := libraries[library]
		if !ok {
			t.Errorf("the APK holds %s, which the notices do not list", library)
			continue
		}
		content, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(content)
		_ = content.Close()
		if err != nil {
			t.Fatal(err)
		}
		// Some libraries of AndroidX write the name of a Gradle task there instead of their version.
		if version := strings.TrimSpace(string(data)); version != "" && version[0] >= '0' && version[0] <= '9' && version != listedVersion {
			t.Errorf("the APK holds %s %s, and the notices list %s", library, version, listedVersion)
		}
	}
	if named == 0 {
		t.Fatalf("%s names no library in META-INF: it is no APK of the app, or the check no longer reads it", path)
	}
}
