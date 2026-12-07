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
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The tests below run shared/scripts/android-build.sh, which builds the phone app in phone.yml, devcontainer.yml and
// release.yml, with stand-ins for mygo and sleep: what Gradle does with the init script that it installs is for a run of CI
// to show, and the script is what decides where the init script is, when, and how often the build runs.

// mirrorInitScript is the name of the init script of the mirror of Maven Central in the init.d of the Gradle user home.
const mirrorInitScript = "vfox-plus-maven-central-mirror.gradle"

// fakeMygo stands in for mygo: each call writes what it saw, the arguments, VFOX_PLUS_MAVEN_MIRROR, ANDROID_NDK_HOME and the
// init scripts of the Gradle user home with their text, and then does what the line of the call in $STATE/outcomes says, as a
// build that passes, one that a download refused, or one that is wrong.
const fakeMygo = `#!/bin/sh
n=$(( $(cat "$STATE/count" 2>/dev/null || echo 0) + 1 ))
echo "$n" > "$STATE/count"
mkdir -p "$STATE/call-$n"
echo "$*" > "$STATE/call-$n/args"
printf '%s' "${VFOX_PLUS_MAVEN_MIRROR:-}" > "$STATE/call-$n/mirror"
printf '%s' "${ANDROID_NDK_HOME:-}" > "$STATE/call-$n/ndk"
for script in "${GRADLE_USER_HOME:-$HOME/.gradle}"/init.d/*; do
  [ -f "$script" ] && cp "$script" "$STATE/call-$n/"
done
case "$(sed -n "${n}p" "$STATE/outcomes")" in
  ok) echo "BUILD SUCCESSFUL"; exit 0 ;;
  refused) echo "Could not GET 'https://repo.maven.apache.org/maven2/a.pom'. Received status code 429 from server: Too Many Requests"; exit 1 ;;
  *) echo "e: file.kt: Unresolved reference"; exit 1 ;;
esac
`

// androidBuildCall is what the stand-in of mygo saw at one call.
type androidBuildCall struct {
	// ndk is ANDROID_NDK_HOME, the NDK that mygo compiles the Go code of the app with.
	args, mirror, ndk string
	// initScripts are the init scripts of the Gradle user home, by their names, with their text.
	initScripts map[string]string
}

// androidBuild is a run of the script.
type androidBuild struct {
	calls  []androidBuildCall
	sleeps []string
	code   int
	output string
	home   string
}

// runAndroidBuild runs the script in a home of its own, with the variables of env and nothing else of the environment of the
// test but PATH, before which the stand-ins of mygo and sleep come. Each call of mygo has the outcome of its place in outcomes.
// prepare, when it is not nil, makes what the home has before the run.
func runAndroidBuild(t *testing.T, env map[string]string, outcomes []string, prepare func(home string)) androidBuild {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("android-build.sh runs in bash on the Linux runners and in the dev container")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash to run android-build.sh with")
	}
	root := t.TempDir()
	home, bin, state, work := filepath.Join(root, "home"), filepath.Join(root, "bin"), filepath.Join(root, "state"), filepath.Join(root, "work")
	for _, dir := range []string{home, bin, state, work} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(bin, "mygo"):       fakeMygo,
		filepath.Join(bin, "sleep"):      "#!/bin/sh\necho \"$1\" >> \"$STATE/sleeps\"\n",
		filepath.Join(state, "outcomes"): strings.Join(outcomes, "\n") + "\n",
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if prepare != nil {
		prepare(home)
	}
	script, err := filepath.Abs(repositoryFile("shared", "scripts", "android-build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, script, "-platform", "android/amd64")
	cmd.Dir = work
	cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + home, "STATE=" + state}
	for name, value := range env {
		cmd.Env = append(cmd.Env, name+"="+strings.ReplaceAll(value, "$ROOT", root))
	}
	out, err := cmd.CombinedOutput()
	run := androidBuild{output: string(out), home: home}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		run.code = exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(state, "sleeps")); err == nil {
		run.sleeps = strings.Fields(string(data))
	}
	for n := 1; ; n++ {
		dir := filepath.Join(state, "call-"+strconv.Itoa(n))
		if _, err := os.Stat(dir); err != nil {
			break
		}
		call := androidBuildCall{initScripts: map[string]string{}}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			switch entry.Name() {
			case "args":
				call.args = strings.TrimSpace(string(data))
			case "mirror":
				call.mirror = string(data)
			case "ndk":
				call.ndk = string(data)
			default:
				call.initScripts[entry.Name()] = string(data)
			}
		}
		run.calls = append(run.calls, call)
	}
	return run
}

// theMirrorInitScript is the init script of the repository, which the script installs.
func theMirrorInitScript(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(repositoryFile("shared", "scripts", "maven-central-mirror.gradle"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Without VFOX_PLUS_MAVEN_MIRROR the build is as it was, and the Gradle user home of a person is left as it is: nothing is
// written into it, not even a directory.
func TestAndroidBuildLeavesTheGradleUserHomeAloneWithoutAMirror(t *testing.T) {
	run := runAndroidBuild(t, nil, []string{"ok"}, nil)
	if run.code != 0 || len(run.calls) != 1 {
		t.Fatalf("the build ended with %d after %d calls of mygo, want 0 after one:\n%s", run.code, len(run.calls), run.output)
	}
	if call := run.calls[0]; len(call.initScripts) != 0 || call.mirror != "" || call.args != "build -platform android/amd64" {
		t.Errorf("mygo was called with %q, the mirror %q and the init scripts %v, want the arguments of the script and nothing else",
			call.args, call.mirror, slices.Sorted(maps.Keys(call.initScripts)))
	}
	if _, err := os.Stat(filepath.Join(run.home, ".gradle")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the script made %s/.gradle without a mirror to read Maven Central at (%v)", run.home, err)
	}
}

// The workflows name a mirror of Maven Central, which answers 429 to the runners of GitHub: the build reads Maven Central there,
// through the init script that Gradle reads in the init.d of its user home, GRADLE_USER_HOME or else ~/.gradle. The script is
// there for the build and is gone after it, and the init scripts that were there before stay.
func TestAndroidBuildReadsMavenCentralAtTheMirrorThatTheWorkflowNames(t *testing.T) {
	const mirror = "https://maven-central.storage-download.googleapis.com/maven2/"
	want := theMirrorInitScript(t)
	for _, test := range []struct {
		name       string
		env        map[string]string
		gradleHome string // from $ROOT, or HOME
		own        bool   // the Gradle user home has an init script of the person already
	}{
		{name: "GRADLE_USER_HOME", env: map[string]string{"GRADLE_USER_HOME": "$ROOT/gradle"}, gradleHome: "gradle"},
		{name: "the home", gradleHome: ""},
		{name: "an init script of the person", gradleHome: "", own: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			env := map[string]string{"VFOX_PLUS_MAVEN_MIRROR": mirror}
			for name, value := range test.env {
				env[name] = value
			}
			var initD string
			run := runAndroidBuild(t, env, []string{"ok"}, func(home string) {
				if test.gradleHome == "" {
					initD = filepath.Join(home, ".gradle", "init.d")
				} else {
					initD = filepath.Join(filepath.Dir(home), test.gradleHome, "init.d")
				}
				if test.own {
					if err := os.MkdirAll(initD, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(initD, "own.gradle"), []byte("// mine\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			})
			if run.code != 0 || len(run.calls) != 1 {
				t.Fatalf("the build ended with %d after %d calls of mygo, want 0 after one:\n%s", run.code, len(run.calls), run.output)
			}
			call := run.calls[0]
			if got, ok := call.initScripts[mirrorInitScript]; !ok || got != want {
				t.Errorf("Gradle found the init scripts %v in %s, want %s with the text of shared/scripts/maven-central-mirror.gradle",
					slices.Sorted(maps.Keys(call.initScripts)), initD, mirrorInitScript)
			}
			if call.mirror != mirror {
				t.Errorf("mygo was given the mirror %q, want %q, which the init script reads", call.mirror, mirror)
			}
			if _, err := os.Stat(filepath.Join(initD, mirrorInitScript)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the init script of the mirror is still in %s after the build (%v)", initD, err)
			}
			if test.own {
				if _, err := os.Stat(filepath.Join(initD, "own.gradle")); err != nil {
					t.Errorf("the init script that the person had is gone: %v", err)
				}
			} else if _, err := os.Stat(initD); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the script left %s, which it made, after the build (%v)", initD, err)
			}
		})
	}
}

// The mirror does not take the place of the tries: a download that is refused or cut, by the mirror, Google's Maven
// repository or the Gradle Plugin Portal, has the build run again, a minute later and then two, three times at most, with the
// mirror each time; a build that is wrong ends at once.
func TestAndroidBuildBuildsAgainWhatADownloadRefused(t *testing.T) {
	env := map[string]string{"VFOX_PLUS_MAVEN_MIRROR": "https://maven-central.storage-download.googleapis.com/maven2/"}
	for _, test := range []struct {
		name     string
		outcomes []string
		code     int
		calls    int
		sleeps   []string
	}{
		{name: "refused, then built", outcomes: []string{"refused", "refused", "ok"}, code: 0, calls: 3, sleeps: []string{"60", "120"}},
		{name: "refused three times", outcomes: []string{"refused", "refused", "refused"}, code: 1, calls: 3, sleeps: []string{"60", "120"}},
		{name: "wrong", outcomes: []string{"wrong"}, code: 1, calls: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			run := runAndroidBuild(t, env, test.outcomes, nil)
			if run.code != test.code || len(run.calls) != test.calls || !slices.Equal(run.sleeps, test.sleeps) {
				t.Fatalf("the build ended with %d after %d calls of mygo and the waits %v, want %d after %d and %v:\n%s",
					run.code, len(run.calls), run.sleeps, test.code, test.calls, test.sleeps, run.output)
			}
			for i, call := range run.calls {
				if _, ok := call.initScripts[mirrorInitScript]; !ok {
					t.Errorf("the call %d of mygo was without the init script of the mirror", i+1)
				}
			}
			if test.code != 0 && !strings.Contains(run.output, "::error::mygo build failed.") {
				t.Errorf("a build that failed does not say so:\n%s", run.output)
			}
		})
	}
}

// mygo compiles the Go code of the app with the NDK that ANDROID_NDK_HOME names, else with the newest one of the SDK, and the
// runners of GitHub set ANDROID_NDK_HOME to an NDK of their own: the APK of phone.yml on 2026-12-07 was built with their r27d,
// while the workflow had installed the r28c of mygo/phone/versions.env. Where the workflow names the pinned NDK
// (ANDROID_NDK_VERSION), mygo has that one from the SDK, and neither the NDK of the runner nor the newest one; the script ends
// before it builds when the SDK does not hold it; and without the variable, as in the dev container, ANDROID_NDK_HOME is what it
// was.
func TestAndroidBuildCompilesWithThePinnedNDK(t *testing.T) {
	const pinned = "30.0.16248370"
	const runnerNDK = "$ROOT/runner/ndk/27.3.13750724"
	pinnedEnv := map[string]string{"ANDROID_HOME": "$ROOT/sdk", "ANDROID_NDK_VERSION": pinned, "ANDROID_NDK_HOME": runnerNDK}
	for _, test := range []struct {
		name string
		env  map[string]string
		// ndks are the versions of the NDK in the SDK.
		ndks []string
		code int
		// want is ANDROID_NDK_HOME at the call of mygo, or "" where the script ends before it builds.
		want string
	}{
		{name: "pinned", env: pinnedEnv, ndks: []string{pinned, "31.0.17000000"}, want: "$ROOT/sdk/ndk/" + pinned},
		{name: "pinned, not in the SDK", env: pinnedEnv, ndks: []string{"31.0.17000000"}, code: 1},
		{name: "pinned, no SDK", env: map[string]string{"ANDROID_NDK_VERSION": pinned, "ANDROID_NDK_HOME": runnerNDK}, code: 1},
		{name: "not pinned", env: map[string]string{"ANDROID_HOME": "$ROOT/sdk", "ANDROID_NDK_HOME": runnerNDK}, ndks: []string{pinned},
			want: runnerNDK},
	} {
		t.Run(test.name, func(t *testing.T) {
			run := runAndroidBuild(t, test.env, []string{"ok"}, func(home string) {
				for _, version := range test.ndks {
					if err := os.MkdirAll(filepath.Join(filepath.Dir(home), "sdk", "ndk", version), 0o755); err != nil {
						t.Fatal(err)
					}
				}
			})
			if test.want == "" {
				if run.code == 0 || len(run.calls) != 0 {
					t.Fatalf("the build ended with %d after %d calls of mygo, want a failure before mygo:\n%s", run.code, len(run.calls), run.output)
				}
				if !strings.Contains(run.output, "::error::The NDK "+pinned+" of mygo/phone/versions.env is not in the Android SDK") {
					t.Errorf("the script does not say that the pinned NDK is missing:\n%s", run.output)
				}
				return
			}
			if run.code != 0 || len(run.calls) != 1 {
				t.Fatalf("the build ended with %d after %d calls of mygo, want 0 after one:\n%s", run.code, len(run.calls), run.output)
			}
			if want := strings.ReplaceAll(test.want, "$ROOT", filepath.Dir(run.home)); run.calls[0].ndk != want {
				t.Errorf("mygo was called with ANDROID_NDK_HOME %q, want %q", run.calls[0].ndk, want)
			}
		})
	}
}
