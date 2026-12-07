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

package release

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestTheMygoCLIIsTheFrameworkOfTheModule keeps the two versions of mygo in step: the CLI that builds the phone app,
// MYGO_VERSION of mygo/phone/versions.env, which the release installs, and the module that the application is built
// with, which mygo/go.mod requires and Dependabot updates alone.
func TestTheMygoCLIIsTheFrameworkOfTheModule(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "mygo", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	version := func(name, text, pattern string) string {
		t.Helper()
		found := regexp.MustCompile(pattern).FindAllStringSubmatch(text, -1)
		if len(found) != 1 {
			t.Fatalf("mygo/%s names the version of mygo %d times, want once", name, len(found))
		}
		return found[0][1]
	}
	cli := version("phone/versions.env", read("phone/versions.env"), `(?m)^MYGO_VERSION=(\S+)\s*$`)
	module := version("go.mod", read("go.mod"), `(?m)^(?:require)?\s*github\.com/egoist/mygo v(\S+)`)
	if cli != module {
		t.Errorf("mygo/phone/versions.env installs the mygo CLI %s, but mygo/go.mod requires mygo %s: keep them in step", cli, module)
	}
}

// TestTheModulesAskForTheGoOfCI keeps one version of Go: the one that the go line of mygo/go.mod asks for, which the jobs of
// CI set up (go-version-file of actions/setup-go), and which the dev container, the sandbox and the image of the gateway copy
// from the official image of Go (TestTheDockerfilesTakeTheGoAndTheGolangciLintOfTheRepository), with no other
// (GOTOOLCHAIN=local). The go line of the tooling module is the same: a module that asks for a newer Go has the jobs of CI
// download it, quietly (GOTOOLCHAIN=auto), while the containers fail with "requires go >= ...". Dependabot raises the go line
// with the modules, and the images of Go: the others are raised with them. mygo/versions.env pinned the version too, as
// GO_VERSION, with which the go lines had to agree: a second copy that only a person raised, which it has no more.
func TestTheModulesAskForTheGoOfCI(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		data, err := os.ReadFile(repositoryFile(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	goLine := regexp.MustCompile(`(?m)^go (\S+)\s*$`)
	source := goLine.FindAllStringSubmatch(read("mygo", "go.mod"), -1)
	if len(source) != 1 {
		t.Fatalf("mygo/go.mod has %d go lines, want one", len(source))
	}
	want := source[0][1]
	for _, module := range [][]string{{"mygo", "go.mod"}, {"shared", "tooling", "go.mod"}} {
		name := filepath.ToSlash(filepath.Join(module...))
		text := read(module...)
		lines := goLine.FindAllStringSubmatch(text, -1)
		if len(lines) != 1 {
			t.Errorf("%s has %d go lines, want one", name, len(lines))
			continue
		}
		if lines[0][1] != want {
			t.Errorf("%s asks for go %s, but mygo/go.mod, whose Go CI and the containers have, asks for go %s: raise them together", name,
				lines[0][1], want)
		}
		// A toolchain line asks for a Go of its own, which the containers do not have either.
		for _, toolchain := range regexp.MustCompile(`(?m)^toolchain (\S+)\s*$`).FindAllStringSubmatch(text, -1) {
			if toolchain[1] != "go"+want {
				t.Errorf("%s asks for the toolchain %s, but CI and the containers have go%s", name, toolchain[1], want)
			}
		}
	}
	if pinned := regexp.MustCompile(`(?m)^GO_VERSION=`).FindString(read("mygo", "versions.env")); pinned != "" {
		t.Errorf("mygo/versions.env pins GO_VERSION: the version of Go is the go line of mygo/go.mod, and a second copy goes apart from it")
	}
}

// fromImage is the image of a FROM line of a Dockerfile, after its options.
var fromImage = regexp.MustCompile(`(?mi)^FROM[ \t]+(?:--\S+[ \t]+)*(\S+)`)

// pinnedImage is an image named by its tag and its digest: the name, the tag.
var pinnedImage = regexp.MustCompile(`^([a-z0-9./_-]+):([A-Za-z0-9._-]+)@sha256:[0-9a-f]{64}$`)

// The Dockerfiles copy Go and golangci-lint from their official images, which they name by digest and Dependabot raises, one
// pull request for each image in all the Dockerfiles (group-by: dependency-name). The Go of the images is the one that
// mygo/go.mod asks for, and golangci-lint the one that the job lint of mygo.yml installs, GOLANGCI_LINT_VERSION of
// mygo/versions.env, so that the containers check the code as CI does: a pull request that raises one of them fails here until
// the others say the same version. Each image is the same one in every Dockerfile. Before, each Dockerfile downloaded Go and
// golangci-lint itself and checked them against checksums of mygo/versions.env, and three grep -Fx of mygo.yml held the
// defaults of the image of the gateway to them.
func TestTheDockerfilesTakeTheGoAndTheGolangciLintOfTheRepository(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		data, err := os.ReadFile(repositoryFile(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	goLines := regexp.MustCompile(`(?m)^go (\S+)\s*$`).FindAllStringSubmatch(read("mygo", "go.mod"), -1)
	if len(goLines) != 1 {
		t.Fatalf("mygo/go.mod has %d go lines, want one", len(goLines))
	}
	lint := regexp.MustCompile(`(?m)^GOLANGCI_LINT_VERSION=(\S+)\s*$`).FindAllStringSubmatch(read("mygo", "versions.env"), -1)
	if len(lint) != 1 {
		t.Fatalf("mygo/versions.env names GOLANGCI_LINT_VERSION %d times, want once", len(lint))
	}
	golang, golangciLint := goLines[0][1], "v"+lint[0][1]
	// The tag of each image that a Dockerfile takes.
	want := map[string]map[string]string{
		"mygo/Dockerfile":          {"golang": golang},
		"mygo/sandbox/Dockerfile":  {"golang": golang, "golangci/golangci-lint": golangciLint},
		".devcontainer/Dockerfile": {"golang": golang, "golangci/golangci-lint": golangciLint},
	}
	taken := map[string]string{} // The image, by its name, as the first Dockerfile takes it.
	for _, dockerfile := range slices.Sorted(maps.Keys(want)) {
		images := want[dockerfile]
		found := map[string]int{}
		for _, match := range fromImage.FindAllStringSubmatch(read(strings.Split(dockerfile, "/")...), -1) {
			reference := match[1]
			name, _, _ := strings.Cut(strings.SplitN(reference, "@", 2)[0], ":")
			if _, ok := images[name]; !ok {
				continue
			}
			found[name]++
			parts := pinnedImage.FindStringSubmatch(reference)
			if parts == nil {
				t.Errorf("%s takes %s, want it by its tag and its digest", dockerfile, reference)
				continue
			}
			if parts[2] != images[name] {
				t.Errorf("%s takes %s, want the tag %s: Go is the one of mygo/go.mod, golangci-lint GOLANGCI_LINT_VERSION of mygo/versions.env; "+
					"raise them together", dockerfile, reference, images[name])
			}
			if first, ok := taken[name]; ok && first != reference {
				t.Errorf("%s takes %s, and another Dockerfile %s: take the same image", dockerfile, reference, first)
			} else if !ok {
				taken[name] = reference
			}
		}
		for _, name := range slices.Sorted(maps.Keys(images)) {
			if found[name] != 1 {
				t.Errorf("%s takes %s %d times, want once", dockerfile, name, found[name])
			}
		}
	}
}

// The dev container downloads the vfox of the end-to-end tests with ADD, which checks the archive against its checksum, and
// which needs the version and the checksum before a step of the image can read mygo/versions.env: so they are the defaults of
// its build arguments, and have to be VFOX_VERSION and VFOX_SHA256 of mygo/versions.env, which CI and the sandbox install.
// Before, a step of the image read them from mygo/versions.env and downloaded vfox with a script of the repository.
func TestTheDevContainerDownloadsTheVfoxOfTheRepository(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		data, err := os.ReadFile(repositoryFile(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	versions, dockerfile := read("mygo", "versions.env"), read(".devcontainer", "Dockerfile")
	for _, name := range []string{"VFOX_VERSION", "VFOX_SHA256"} {
		pinned := regexp.MustCompile(`(?m)^`+name+`=(\S+)\s*$`).FindAllStringSubmatch(versions, -1)
		if len(pinned) != 1 {
			t.Fatalf("mygo/versions.env names %s %d times, want once", name, len(pinned))
		}
		defaults := regexp.MustCompile(`(?m)^ARG `+name+`=(\S+)\s*$`).FindAllStringSubmatch(dockerfile, -1)
		if len(defaults) != 1 {
			t.Errorf(".devcontainer/Dockerfile has %d build arguments %s with a default, want one", len(defaults), name)
			continue
		}
		if defaults[0][1] != pinned[0][1] {
			t.Errorf(".devcontainer/Dockerfile downloads vfox with %s=%s, but mygo/versions.env has %s: raise them together", name,
				defaults[0][1], pinned[0][1])
		}
	}
	download := regexp.MustCompile(`(?m)^ADD --checksum=sha256:\$\{VFOX_SHA256\} https://github\.com/version-fox/vfox/releases/download/v\$\{VFOX_VERSION\}/vfox_\$\{VFOX_VERSION\}_linux_x86_64\.tar\.gz \S+$`)
	if !download.MatchString(dockerfile) {
		t.Error(".devcontainer/Dockerfile does not download the release of vfox of VFOX_VERSION with ADD, checked against VFOX_SHA256")
	}
}

// From the command-line tools 23.0 on, sdkmanager hands its work to the Android CLI, which the launcher of the tools downloads
// at its first run from the address of the latest version, with no checksum, and which then sends usage data to Google
// (play.google.com) unless it is given --no-metrics: the build of the dev container did both. So the image downloads the CLI of
// ANDROID_CLI_VERSION of mygo/phone/versions.env, checks it against ANDROID_CLI_SHA256 and names it to sdkmanager
// (ANDROID_CLI_BIN) before sdkmanager first runs, puts --no-metrics in the ~/.androidrc of root, for the build, and of vscode,
// for the container, and fails when the CLI collected usage data all the same.
func TestTheDevContainerRunsThePinnedAndroidCLIWithoutUsageData(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		data, err := os.ReadFile(repositoryFile(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	versions, dockerfile := read("mygo", "phone", "versions.env"), read(".devcontainer", "Dockerfile")
	for _, pin := range []struct{ name, value string }{{"ANDROID_CLI_VERSION", `\d+\.\d+\.\d+`}, {"ANDROID_CLI_SHA256", `[0-9a-f]{64}`}} {
		if found := regexp.MustCompile(`(?m)^`+pin.name+`=`+pin.value+`\s*$`).FindAllString(versions, -1); len(found) != 1 {
			t.Errorf("mygo/phone/versions.env pins %s %d times, want once", pin.name, len(found))
		}
	}
	if strings.Contains(dockerfile, "android/cli/latest") {
		t.Error(".devcontainer/Dockerfile names the latest Android CLI, which no checksum can pin")
	}
	sdkmanager := strings.Index(dockerfile, `"$sdkmanager"`)
	if sdkmanager < 0 {
		t.Fatal(".devcontainer/Dockerfile does not run sdkmanager any more: update this test")
	}
	for _, step := range []struct{ what, text string }{
		{"names the CLI to sdkmanager in the image", "ANDROID_CLI_BIN=/opt/android-cli/android-cli"},
		{"downloads the CLI of ANDROID_CLI_VERSION",
			`-o "$ANDROID_CLI_BIN" \` + "\n" + `  "https://dl.google.com/android/cli/${ANDROID_CLI_VERSION}/linux_x86_64/android-cli"`},
		{"checks the CLI against ANDROID_CLI_SHA256", `echo "$ANDROID_CLI_SHA256  $ANDROID_CLI_BIN" | sha256sum --check --strict -`},
		{"turns the usage data off for the build", `printf '%s\n' --no-metrics > /root/.androidrc`},
		{"turns the usage data off in the container", `install -m 644 -o vscode -g vscode /root/.androidrc /home/vscode/.androidrc`},
	} {
		switch at := strings.Index(dockerfile, step.text); {
		case at < 0:
			t.Errorf(".devcontainer/Dockerfile no longer %s: %s", step.what, step.text)
		case at > sdkmanager:
			t.Errorf(".devcontainer/Dockerfile %s only after sdkmanager runs", step.what)
		}
	}
	if guard := strings.Index(dockerfile, "if [ -e /root/.android/cli/analytics ]; then"); guard < sdkmanager {
		t.Error(".devcontainer/Dockerfile does not fail, after sdkmanager, when the Android CLI collected usage data")
	}
}
