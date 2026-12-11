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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeAndroidCLI stands in for the Android CLI: it records how it was run and installs each package that it is given into
// ANDROID_HOME, but those of $MISSING, for which it ends with 0 all the same, as the CLI does.
const fakeAndroidCLI = `#!/bin/sh
echo "$*" >> "$STATE/calls"
[ "$1 $2 $3" = "--no-metrics sdk install" ] || exit 2
shift 3
for package in "$@"; do
  case " $MISSING " in *" $package "*) echo "Package $package not found."; continue ;; esac
  mkdir -p "$ANDROID_HOME/${package%@*}" && : > "$ANDROID_HOME/${package%@*}/package.xml"
done
`

// The Android CLI ends with 0 for a package that it does not have, so shared/scripts/android-packages.sh looks for each
// package once it ran, tries again where one is missing, and fails when one stays so. It runs the CLI of
// ANDROID_CLI_VERSION that matches ANDROID_CLI_SHA256, with --no-metrics.
func TestAndroidPackagesAreLookedForOnceTheCLIRan(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("android-packages.sh runs in bash on the Linux runners")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash to run android-packages.sh with")
	}
	script, err := filepath.Abs(repositoryFile("shared", "scripts", "android-packages.sh"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(fakeAndroidCLI))
	for _, test := range []struct {
		name, missing string
		code, calls   int
	}{
		{name: "installed", calls: 1},
		{name: "one missing", missing: "ndk/30.0.1", code: 1, calls: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			sdk, temp, bin, state := filepath.Join(root, "sdk"), filepath.Join(root, "temp"), filepath.Join(root, "bin"), filepath.Join(root, "state")
			for _, dir := range []string{sdk, temp, bin, state} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			// The CLI is in the temporary directory already, as the script downloads it where it is not, and sleep does not wait.
			for path, text := range map[string]string{filepath.Join(temp, "android-cli"): fakeAndroidCLI, filepath.Join(bin, "sleep"): "#!/bin/sh\n"} {
				if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(bash, script, "platform-tools", "ndk/30.0.1")
			cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "STATE=" + state, "MISSING=" + test.missing,
				"ANDROID_HOME=" + sdk, "RUNNER_TEMP=" + temp, "ANDROID_CLI_VERSION=1.2.3", "ANDROID_CLI_SHA256=" + hex.EncodeToString(sum[:])}
			out, err := cmd.CombinedOutput()
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != test.code {
				t.Errorf("the script ended with %d, want %d:\n%s", code, test.code, out)
			}
			calls, err := os.ReadFile(filepath.Join(state, "calls"))
			if err != nil {
				t.Fatalf("the CLI did not run: %v\n%s", err, out)
			}
			want := strings.Repeat("--no-metrics sdk install platform-tools ndk/30.0.1\n", test.calls)
			if string(calls) != want {
				t.Errorf("the CLI ran as %q, want %q", calls, want)
			}
			if test.missing != "" && !strings.Contains(string(out), "did not install: "+test.missing) {
				t.Errorf("the script does not name what is missing:\n%s", out)
			}
		})
	}
}
