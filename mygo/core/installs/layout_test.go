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

//go:build !windows

// The profiles of the repository find the SDKs where the tools that install them
// put them.

package installs

import (
	"slices"
	"strings"
	"testing"
)

func TestTheProfilesFindTheSDKsOfLinux(t *testing.T) {
	const h = "/home/tester"
	files := map[string]string{
		// Node.js of version managers, one of which links another, and the package
		// of apt.
		h + "/.nvm/versions/node/v22.11.0/bin/node":                          "x",
		h + "/.local/share/fnm/node-versions/v20.18.1/installation/bin/node": "x",
		h + "/.volta/tools/image/node/18.20.5/bin/node":                      "x",
		h + "/.local/share/pnpm/nodejs/21.7.3/bin/node":                      "x",
		h + "/.asdf/installs/nodejs/23.3.0/bin/node":                         "x",
		h + "/.local/share/mise/installs/node/22.2.0/bin/node":               "x",
		h + "/.local/share/mise/installs/node/22":                            "->22.2.0",
		h + "/.local/share/mise/installs/node/latest":                        "->22.2.0",
		h + "/.version-fox/cache/nodejs/v-19.0.0/nodejs-19.0.0/bin/node":     "x",
		h + "/.asdf/installs/nodejs/19.0.0":                                  "->../../../.version-fox/cache/nodejs/v-19.0.0/nodejs-19.0.0",
		"/home/linuxbrew/.linuxbrew/Cellar/node/23.1.0/bin/node":             "x",
		"/usr/bin/node":  "x",
		"/usr/bin/cmake": "x",
		"/usr/bin/clang": "x",
		// The database of dpkg, with a package that was removed.
		"/var/lib/dpkg/status": "Package: nodejs\nStatus: install ok installed\nVersion: 18.19.1+dfsg-6ubuntu5\n\n" +
			"Package: cmake\nStatus: install ok installed\nVersion: 3.28.3-1build7\n\n" +
			"Package: clang\nStatus: deinstall ok config-files\nVersion: 1:18.0-59\n\n" +
			"Package: python3\nStatus: install ok installed\nVersion: 3.12.3-0ubuntu2\n",
		// JDKs: of SDKMAN!, and of the system with the links of its alternatives.
		h + "/.sdkman/candidates/java/21.0.5-tem/bin/java":                         "x",
		h + "/.sdkman/candidates/java/current":                                     "->21.0.5-tem",
		"/usr/lib/jvm/java-17-openjdk-amd64/bin/java":                              "x",
		"/usr/lib/jvm/java-17-openjdk-amd64/release":                               "IMPLEMENTOR=\"Ubuntu\"\nJAVA_VERSION=\"17.0.13\"\n",
		"/usr/lib/jvm/java-1.17.0-openjdk-amd64":                                   "->java-17-openjdk-amd64",
		h + "/.gradle/jdks/eclipse_adoptium-11/bin/java":                           "x",
		h + "/.gradle/jdks/eclipse_adoptium-11/release":                            "JAVA_VERSION=\"11.0.25\"\n",
		h + "/.pyenv/versions/3.13.0/bin/python3":                                  "x",
		h + "/miniconda3/bin/python":                                               "x",
		h + "/miniconda3/conda-meta/python-3.12.4-h5148396_1.json":                 "{}",
		h + "/.local/share/uv/python/cpython-3.11.10-linux-x86_64-gnu/bin/python3": "x",
		"/usr/bin/python3": "x",
		// Go of go.dev, of `go install golang.org/dl/...`, of the toolchains that
		// Go downloads and of asdf, whose home is a folder within.
		"/usr/local/go/bin/go":       "x",
		"/usr/local/go/VERSION":      "go1.23.4\ntime 2024-11-27T20:27:20Z\n",
		h + "/sdk/go1.22.10/bin/go":  "x",
		h + "/sdk/go1.22.10/VERSION": "go1.22.10",
		h + "/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24rc1.linux-amd64/bin/go":  "x",
		h + "/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24rc1.linux-amd64/VERSION": "go1.24rc1\n",
		h + "/.asdf/installs/golang/1.21.13/go/bin/go":                              "x",
		h + "/.asdf/installs/golang/1.21.13/go/VERSION":                             "go1.21.13\n",
		"/usr/share/dotnet/dotnet":                                                  "x",
		"/usr/share/dotnet/shared/Microsoft.NETCore.App/8.0.11/x":                   "",
		"/usr/share/dotnet/shared/Microsoft.NETCore.App/10.0.0/x":                   "",
		// Flutter, whose Dart is an SDK of its own.
		h + "/flutter/bin/flutter":                          "x",
		h + "/flutter/bin/cache/flutter.version.json":       "{\n  \"frameworkVersion\": \"3.38.1\",\n  \"flutterVersion\": \"3.38.1\"\n}",
		h + "/flutter/bin/cache/dart-sdk/bin/dart":          "x",
		h + "/flutter/bin/cache/dart-sdk/version":           "3.10.0\n",
		h + "/fvm/versions/3.27.0/bin/flutter":              "x",
		h + "/.deno/bin/deno":                               "x",
		h + "/.zvm/0.13.0/zig":                              "x",
		"/opt/cmake-3.31.1-linux-x86_64/bin/cmake":          "x",
		"/opt/cmake-3.31.1-linux-x86_64/share/cmake-3.31/x": "",
		"/usr/lib/llvm-18/bin/clang":                        "x",
		"/usr/lib/llvm-18/lib/clang/18/include/x":           "",
		// The wrappers of Gradle and Maven download their distributions.
		h + "/.gradle/wrapper/dists/gradle-8.10.2-bin/a04bxj/gradle-8.10.2/bin/gradle":                     "x",
		h + "/.gradle/wrapper/dists/gradle-8.10.2-bin/a04bxj/gradle-8.10.2/lib/gradle-launcher-8.10.2.jar": "",
		h + "/.m2/wrapper/dists/apache-maven-3.9.9/3477a4f1/bin/mvn":                                       "x",
		h + "/.m2/wrapper/dists/apache-maven-3.9.9/3477a4f1/lib/maven-core-3.9.9.jar":                      "",
		"/usr/share/kotlinc/bin/kotlinc":                                                                   "x",
		"/usr/share/kotlinc/build.txt":                                                                     "2.1.0-release-394\n",
		"/usr/share/scala-2.13/bin/scala":                                                                  "x",
		"/usr/share/groovy/bin/groovy":                                                                     "x",
		"/usr/share/groovy/lib/groovy-2.4.21.jar":                                                          "",
		"/usr/share/groovy/lib/groovy-ant-2.4.21.jar":                                                      "",
		"/usr/bin/php":                            "->php8.3",
		"/usr/bin/php8.3":                         "x",
		"/usr/lib/erlang/bin/erl":                 "x",
		"/usr/lib/erlang/releases/27/OTP_VERSION": "27.1.2\n",
		h + "/.elixir-install/installs/elixir/1.17.3-otp-27/bin/elixir": "x",
		"/opt/etcd-v3.5.17-linux-amd64/etcd":                            "x",
		h + "/.sdkman/candidates/maven/3.8.8/bin/mvn":                   "x",
		// Gradle wherever vfox-gradle looks for it: the manual's directories, the
		// packages of Arch Linux and snap, a Homebrew keg of the user's with a
		// revision, mise, whose default backend keeps the home one level down and
		// names links such as `8`, asdf, and GRADLE_HOME.
		"/usr/local/gradle/gradle-9.9.2/bin/gradle":                                                  "x",
		"/usr/local/gradle/gradle-9.9.2/lib/gradle-launcher-9.9.2.jar":                               "",
		"/opt/gradle-9.9.1/bin/gradle":                                                               "x",
		"/opt/gradle-9.9.1/lib/gradle-launcher-9.9.1.jar":                                            "",
		"/usr/share/java/gradle/bin/gradle":                                                          "x",
		"/usr/share/java/gradle/lib/gradle-launcher-9.9.0.jar":                                       "",
		"/snap/gradle/522/opt/gradle/bin/gradle":                                                     "x",
		"/snap/gradle/522/opt/gradle/lib/gradle-launcher-8.14.6.jar":                                 "",
		"/snap/gradle/current":                                                                       "->522",
		h + "/.linuxbrew/Cellar/gradle/9.7.0_1/libexec/bin/gradle":                                   "x",
		h + "/.local/share/mise/installs/gradle/8.14.8/gradle-8.14.8/bin/gradle":                     "x",
		h + "/.local/share/mise/installs/gradle/8.14.8/gradle-8.14.8/lib/gradle-launcher-8.14.8.jar": "",
		h + "/.local/share/mise/installs/gradle/8":                                                   "->8.14.8",
		h + "/.local/share/mise/installs/gradle/latest":                                              "->8.14.8",
		h + "/.asdf/installs/gradle/8.9/gradle-8.9/bin/gradle":                                       "x",
		h + "/.asdf/installs/gradle/8.9/gradle-8.9/lib/gradle-launcher-8.9.jar":                      "",
		"/srv/gradle/bin/gradle":                                                                     "x",
		"/srv/gradle/lib/gradle-launcher-8.8.jar":                                                    "",
	}
	expect(t, find(t, "linux", files, map[string]string{"GRADLE_HOME": "/srv/gradle"}), []string{
		"nodejs nvm 22.11.0 " + h + "/.nvm/versions/node/v22.11.0",
		"nodejs fnm 20.18.1 " + h + "/.local/share/fnm/node-versions/v20.18.1/installation",
		"nodejs volta 18.20.5 " + h + "/.volta/tools/image/node/18.20.5",
		"nodejs pnpm 21.7.3 " + h + "/.local/share/pnpm/nodejs/21.7.3",
		"nodejs asdf 23.3.0 " + h + "/.asdf/installs/nodejs/23.3.0",
		"nodejs mise 22.2.0 " + h + "/.local/share/mise/installs/node/22.2.0",
		"nodejs homebrew 23.1.0 /home/linuxbrew/.linuxbrew/Cellar/node/23.1.0",
		"nodejs apt 18.19.1 /usr shared",
		"cmake apt 3.28.3 /usr shared",
		"cmake manual 3.31 /opt/cmake-3.31.1-linux-x86_64",
		"java sdkman 21.0.5-tem " + h + "/.sdkman/candidates/java/21.0.5-tem",
		"java system 17.0.13 /usr/lib/jvm/java-17-openjdk-amd64",
		"java gradle 11.0.25 " + h + "/.gradle/jdks/eclipse_adoptium-11",
		"python pyenv 3.13.0 " + h + "/.pyenv/versions/3.13.0",
		"python conda 3.12.4 " + h + "/miniconda3",
		"python uv 3.11.10 " + h + "/.local/share/uv/python/cpython-3.11.10-linux-x86_64-gnu",
		"python apt 3.12.3 /usr shared",
		"golang golang-org 1.23.4 /usr/local/go",
		"golang go-dl 1.22.10 " + h + "/sdk/go1.22.10",
		"golang go-toolchain 1.24rc1 " + h + "/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24rc1.linux-amd64",
		"golang asdf 1.21.13 " + h + "/.asdf/installs/golang/1.21.13/go",
		"dotnet system 10.0.0 /usr/share/dotnet",
		"flutter manual 3.38.1 " + h + "/flutter",
		"flutter fvm 3.27.0 " + h + "/fvm/versions/3.27.0",
		"dart flutter 3.10.0 " + h + "/flutter/bin/cache/dart-sdk",
		"deno deno-install  " + h + "/.deno/bin",
		"zig zvm 0.13.0 " + h + "/.zvm/0.13.0",
		"clang apt-llvm 18 /usr/lib/llvm-18",
		"gradle gradle-wrapper 8.10.2 " + h + "/.gradle/wrapper/dists/gradle-8.10.2-bin/a04bxj/gradle-8.10.2",
		"maven maven-wrapper 3.9.9 " + h + "/.m2/wrapper/dists/apache-maven-3.9.9/3477a4f1",
		"maven sdkman 3.8.8 " + h + "/.sdkman/candidates/maven/3.8.8",
		"kotlin system 2.1.0 /usr/share/kotlinc",
		"scala apt 2.13 /usr/share/scala-2.13",
		"groovy apt 2.4.21 /usr/share/groovy",
		"php apt 8.3 /usr shared",
		"erlang system 27.1.2 /usr/lib/erlang",
		"elixir elixir-install 1.17.3-otp-27 " + h + "/.elixir-install/installs/elixir/1.17.3-otp-27",
		"etcd manual 3.5.17 /opt/etcd-v3.5.17-linux-amd64",
		"gradle manual 9.9.2 /usr/local/gradle/gradle-9.9.2",
		"gradle manual 9.9.1 /opt/gradle-9.9.1",
		"gradle system 9.9.0 /usr/share/java/gradle",
		"gradle snap 8.14.6 /snap/gradle/current/opt/gradle -> /snap/gradle/522/opt/gradle",
		"gradle homebrew 9.7.0 " + h + "/.linuxbrew/Cellar/gradle/9.7.0_1/libexec",
		"gradle mise 8.14.8 " + h + "/.local/share/mise/installs/gradle/8.14.8/gradle-8.14.8",
		"gradle asdf 8.9 " + h + "/.asdf/installs/gradle/8.9/gradle-8.9",
		"gradle manual 8.8 /srv/gradle",
	})
}

// Flutter wherever vfox-flutter looks, with the folders of FVM and mise moved by their variables, and the
// release as it reads it: the record of the SDK, or the version file that releases before 3.38 wrote, and
// never the 0.0.0-unknown of a checkout without a release tag.
func TestTheProfilesFindFlutterWhereItsPluginLooks(t *testing.T) {
	const h = "/home/tester"
	record := func(version string) string {
		return `{"frameworkVersion": "` + version + `", "flutterVersion": "` + version + `"}`
	}
	files := map[string]string{
		// FVM 2 names its folder with FVM_HOME; an SDK of a channel records its release, and one that has
		// recorded none yet is read by the name of its folder, which a channel has no digit in.
		"/srv/fvm2/versions/3.10.0/bin/flutter":                    "x",
		"/srv/fvm2/versions/3.10.0/version":                        "3.10.0\n",
		"/srv/fvm2/versions/stable/bin/flutter":                    "x",
		"/srv/fvm2/versions/stable/bin/cache/flutter.version.json": record("3.27.4"),
		"/srv/fvm2/versions/3.22.3/bin/flutter":                    "x",
		"/srv/fvm2/versions/master/bin/flutter":                    "x",
		// mise below XDG_DATA_HOME, with the link that it makes to the newest.
		"/srv/xdg/mise/installs/flutter/3.29.0/bin/flutter":                    "x",
		"/srv/xdg/mise/installs/flutter/3.29.0/bin/cache/flutter.version.json": record("3.29.0"),
		"/srv/xdg/mise/installs/flutter/latest":                                "->3.29.0",
		// asdf and a manual install of a release that records itself in its version file alone, and one of
		// an old release; a checkout without a release tag is left out.
		h + "/.asdf/installs/flutter/3.7.12/bin/flutter": "x",
		h + "/.asdf/installs/flutter/3.7.12/version":     "3.7.12\n",
		"/usr/local/flutter/bin/flutter":                 "x",
		"/usr/local/flutter/version":                     "3.3.10\n",
		h + "/develop/flutter/bin/flutter":               "x",
		h + "/develop/flutter/version":                   "0.9.4\n",
		"/opt/flutter/bin/flutter":                       "x",
		"/opt/flutter/bin/cache/flutter.version.json":    record("0.0.0-unknown"),
		"/opt/flutter/version":                           "0.0.0-unknown\n",
	}
	expect(t, find(t, "linux", files, map[string]string{"FVM_HOME": "/srv/fvm2", "XDG_DATA_HOME": "/srv/xdg"}), []string{
		"flutter fvm 3.10.0 /srv/fvm2/versions/3.10.0",
		"flutter fvm 3.27.4 /srv/fvm2/versions/stable",
		"flutter fvm 3.22.3 /srv/fvm2/versions/3.22.3",
		"flutter mise 3.29.0 /srv/xdg/mise/installs/flutter/3.29.0",
		"flutter asdf 3.7.12 " + h + "/.asdf/installs/flutter/3.7.12",
		"flutter manual 3.3.10 /usr/local/flutter",
		"flutter manual 0.9.4 " + h + "/develop/flutter",
	})
	// The cask of Homebrew keeps the SDK in share/flutter, with a link to it in its Caskroom, and older
	// ones kept it in the Caskroom.
	files = map[string]string{
		"/opt/homebrew/share/flutter/bin/flutter":                    "x",
		"/opt/homebrew/share/flutter/bin/cache/flutter.version.json": record("3.50.1"),
		"/opt/homebrew/Caskroom/flutter/3.50.1/flutter":              "->../../../share/flutter",
		"/usr/local/Caskroom/flutter/3.7.0/flutter/bin/flutter":      "x",
		"/usr/local/Caskroom/flutter/3.7.0/flutter/version":          "3.7.0\n",
	}
	expect(t, find(t, "darwin", files, nil), []string{
		"flutter homebrew 3.50.1 /opt/homebrew/share/flutter",
		"flutter homebrew 3.7.0 /usr/local/Caskroom/flutter/3.7.0/flutter",
	})
	// On Linux the cask keeps it in share/flutter too.
	files = map[string]string{
		"/home/linuxbrew/.linuxbrew/share/flutter/bin/flutter":                    "x",
		"/home/linuxbrew/.linuxbrew/share/flutter/bin/cache/flutter.version.json": record("3.50.1"),
		h + "/.linuxbrew/share/flutter/bin/flutter":                               "x",
		h + "/.linuxbrew/share/flutter/version":                                   "3.7.0\n",
	}
	expect(t, find(t, "linux", files, nil), []string{
		"flutter homebrew 3.50.1 /home/linuxbrew/.linuxbrew/share/flutter",
		"flutter homebrew 3.7.0 " + h + "/.linuxbrew/share/flutter",
	})
	// Casks that keep the SDK in their Caskroom, in the prefixes of Linux and in one that HOMEBREW_PREFIX
	// names, whose share/flutter its own Caskroom links.
	files = map[string]string{
		"/home/linuxbrew/.linuxbrew/Caskroom/flutter/3.29.0/flutter/bin/flutter":                    "x",
		"/home/linuxbrew/.linuxbrew/Caskroom/flutter/3.29.0/flutter/bin/cache/flutter.version.json": record("3.29.0"),
		h + "/.linuxbrew/Caskroom/flutter/3.27.4/flutter/bin/flutter":                               "x",
		h + "/.linuxbrew/Caskroom/flutter/3.27.4/flutter/version":                                   "3.27.4\n",
		"/srv/brew/share/flutter/bin/flutter":                                                       "x",
		"/srv/brew/share/flutter/bin/cache/flutter.version.json":                                    record("3.50.2"),
		"/srv/brew/Caskroom/flutter/3.50.2/flutter":                                                 "->../../../share/flutter",
		"/srv/brew/Caskroom/flutter/3.24.5/flutter/bin/flutter":                                     "x",
		"/srv/brew/Caskroom/flutter/3.24.5/flutter/version":                                         "3.24.5\n",
	}
	for _, goos := range []string{"linux", "darwin"} {
		want := []string{
			"flutter homebrew 3.50.2 /srv/brew/share/flutter",
			"flutter homebrew 3.24.5 /srv/brew/Caskroom/flutter/3.24.5/flutter",
		}
		if goos == "linux" {
			want = append(want,
				"flutter homebrew 3.29.0 /home/linuxbrew/.linuxbrew/Caskroom/flutter/3.29.0/flutter",
				"flutter homebrew 3.27.4 "+h+"/.linuxbrew/Caskroom/flutter/3.27.4/flutter",
			)
		}
		expect(t, find(t, goos, files, map[string]string{"HOMEBREW_PREFIX": "/srv/brew/"}), want)
	}
}

// The Dart that Flutter brings, in a Flutter unpacked by hand and in that of the cask of Homebrew, which
// keeps it in share/flutter on macOS and on Linux.
func TestTheProfilesFindTheDartThatFlutterBrings(t *testing.T) {
	const h = "/home/tester"
	files := func(flutters map[string]string) map[string]string {
		found := map[string]string{}
		for flutter, version := range flutters {
			found[flutter+"/bin/cache/dart-sdk/bin/dart"] = "x"
			found[flutter+"/bin/cache/dart-sdk/version"] = version + "\n"
		}
		return found
	}
	dart := func(goos string, flutters map[string]string, want ...string) {
		t.Helper()
		var got []string
		for _, line := range find(t, goos, files(flutters), nil) {
			if strings.HasPrefix(line, "dart ") {
				got = append(got, line)
			}
		}
		expect(t, got, want)
	}
	dart("linux", map[string]string{
		"/usr/local/flutter":                       "3.9.4",
		"/home/linuxbrew/.linuxbrew/share/flutter": "3.14.0",
		h + "/.linuxbrew/share/flutter":            "3.13.5",
	},
		"dart flutter 3.9.4 /usr/local/flutter/bin/cache/dart-sdk",
		"dart flutter 3.14.0 /home/linuxbrew/.linuxbrew/share/flutter/bin/cache/dart-sdk",
		"dart flutter 3.13.5 "+h+"/.linuxbrew/share/flutter/bin/cache/dart-sdk",
	)
	dart("darwin", map[string]string{"/opt/homebrew/share/flutter": "3.14.0", "/usr/local/share/flutter": "3.13.5"},
		"dart flutter 3.14.0 /opt/homebrew/share/flutter/bin/cache/dart-sdk",
		"dart flutter 3.13.5 /usr/local/share/flutter/bin/cache/dart-sdk",
	)
}

// The Dart of the formulae of Homebrew: dart of the tap of Dart, and dart-sdk of homebrew-core. Both keep
// the SDK in libexec of their keg in the Cellar, which opt links.
func TestTheProfilesFindTheDartOfHomebrewsFormulae(t *testing.T) {
	const h = "/home/tester"
	dart := func(goos string, kegs map[string]string, want ...string) {
		t.Helper()
		files := map[string]string{}
		for keg, version := range kegs {
			files[keg+"/libexec/bin/dart"] = "x"
			files[keg+"/libexec/version"] = version + "\n"
		}
		var got []string
		for _, line := range find(t, goos, files, nil) {
			if strings.HasPrefix(line, "dart ") {
				got = append(got, line)
			}
		}
		expect(t, got, want)
	}
	dart("linux", map[string]string{
		"/home/linuxbrew/.linuxbrew/opt/dart":     "3.13.5",
		"/home/linuxbrew/.linuxbrew/opt/dart-sdk": "3.14.2",
		h + "/.linuxbrew/opt/dart":                "3.12.2",
		h + "/.linuxbrew/opt/dart-sdk":            "3.11.6",
	},
		"dart homebrew 3.11.6 "+h+"/.linuxbrew/opt/dart-sdk/libexec",
		"dart homebrew 3.12.2 "+h+"/.linuxbrew/opt/dart/libexec",
		"dart homebrew 3.13.5 /home/linuxbrew/.linuxbrew/opt/dart/libexec",
		"dart homebrew 3.14.2 /home/linuxbrew/.linuxbrew/opt/dart-sdk/libexec",
	)
	dart("darwin", map[string]string{
		"/opt/homebrew/opt/dart":     "3.13.5",
		"/opt/homebrew/opt/dart-sdk": "3.14.2",
		"/usr/local/opt/dart":        "3.12.2",
		"/usr/local/opt/dart-sdk":    "3.11.6",
	},
		"dart homebrew 3.11.6 /usr/local/opt/dart-sdk/libexec",
		"dart homebrew 3.12.2 /usr/local/opt/dart/libexec",
		"dart homebrew 3.13.5 /opt/homebrew/opt/dart/libexec",
		"dart homebrew 3.14.2 /opt/homebrew/opt/dart-sdk/libexec",
	)
}

// The kegs of the formulae of Homebrew in its Cellar, those that opt does not link too, and in the prefix that
// HOMEBREW_PREFIX names, with the Dart of its flutter cask. A keg that opt links is listed once, by its
// own folder.
func TestTheProfilesFindTheDartOfHomebrewsKegs(t *testing.T) {
	const h = "/home/tester"
	files := map[string]string{}
	keg := func(folder, version string) {
		files[folder+"/libexec/bin/dart"] = "x"
		files[folder+"/libexec/version"] = version + "\n"
	}
	keg("/home/linuxbrew/.linuxbrew/Cellar/dart/3.13.5", "3.13.5")
	keg(h+"/.linuxbrew/Cellar/dart-sdk/3.12.2", "3.12.2")
	keg("/opt/homebrew/Cellar/dart/3.11.6", "3.11.6")
	keg("/usr/local/Cellar/dart-sdk/3.10.4", "3.10.4")
	keg("/srv/brew/Cellar/dart/3.14.1", "3.14.1")
	keg("/srv/brew/Cellar/dart-sdk/3.14.2_1", "3.14.2")
	files["/srv/brew/opt/dart-sdk"] = "->../Cellar/dart-sdk/3.14.2_1"
	files["/srv/brew/share/flutter/bin/cache/dart-sdk/bin/dart"] = "x"
	files["/srv/brew/share/flutter/bin/cache/dart-sdk/version"] = "3.14.0\n"
	dart := func(goos string, want ...string) {
		t.Helper()
		var got []string
		for _, line := range find(t, goos, files, map[string]string{"HOMEBREW_PREFIX": "/srv/brew"}) {
			if strings.HasPrefix(line, "dart ") {
				got = append(got, line)
			}
		}
		expect(t, got, want)
	}
	custom := []string{
		"dart flutter 3.14.0 /srv/brew/share/flutter/bin/cache/dart-sdk",
		"dart homebrew 3.14.1 /srv/brew/Cellar/dart/3.14.1/libexec",
		"dart homebrew 3.14.2 /srv/brew/Cellar/dart-sdk/3.14.2_1/libexec",
	}
	dart("linux", append(slices.Clone(custom),
		"dart homebrew 3.13.5 /home/linuxbrew/.linuxbrew/Cellar/dart/3.13.5/libexec",
		"dart homebrew 3.12.2 "+h+"/.linuxbrew/Cellar/dart-sdk/3.12.2/libexec",
	)...)
	dart("darwin", append(slices.Clone(custom),
		"dart homebrew 3.11.6 /opt/homebrew/Cellar/dart/3.11.6/libexec",
		"dart homebrew 3.10.4 /usr/local/Cellar/dart-sdk/3.10.4/libexec",
	)...)
}

func TestTheProfilesFindTheSDKsOfMacOS(t *testing.T) {
	const h = "/home/tester"
	files := map[string]string{
		"/opt/homebrew/Cellar/openjdk@17/17.0.13/libexec/openjdk.jdk/Contents/Home/bin/java": "x",
		"/opt/homebrew/Cellar/openjdk@17/17.0.13/libexec/openjdk.jdk/Contents/Home/release":  "JAVA_VERSION=\"17.0.13\"\n",
		"/opt/homebrew/opt/openjdk@17":                                                     "->../Cellar/openjdk@17/17.0.13",
		"/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home/bin/java":          "x",
		"/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home/release":           "JAVA_VERSION=\"21.0.5\"\n",
		h + "/Library/Application Support/fnm/node-versions/v22.0.0/installation/bin/node": "x",
		"/opt/homebrew/Cellar/node@20/20.18.1_1/bin/node":                                  "x",
		"/opt/homebrew/Cellar/go/1.23.4/libexec/bin/go":                                    "x",
		"/Applications/CMake.app/Contents/bin/cmake":                                       "x",
		"/Applications/CMake.app/Contents/share/cmake-3.31/x":                              "",
		h + "/dev/go/bin/go":                                           "x",
		h + "/dev/go/VERSION":                                          "go1.20.14",
		"/usr/local/gradle/gradle-9.9.2/bin/gradle":                    "x",
		"/usr/local/gradle/gradle-9.9.2/lib/gradle-launcher-9.9.2.jar": "",
		"/opt/local/share/java/gradle/bin/gradle":                      "x",
		"/opt/local/share/java/gradle/lib/gradle-launcher-9.9.3.jar":   "",
		"/opt/homebrew/Cellar/gradle/9.9.1/libexec/bin/gradle":         "x",
	}
	expect(t, find(t, "darwin", files, map[string]string{"GOENV_ROOT": h + "/none"}), []string{
		// Homebrew keeps the path in opt as it upgrades.
		"java homebrew 17.0.13 /opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home -> /opt/homebrew/Cellar/openjdk@17/17.0.13/libexec/openjdk.jdk/Contents/Home",
		"java installer 21.0.5 /Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home",
		"nodejs fnm 22.0.0 " + h + "/Library/Application Support/fnm/node-versions/v22.0.0/installation",
		"nodejs homebrew 20.18.1 /opt/homebrew/Cellar/node@20/20.18.1_1",
		"golang homebrew 1.23.4 /opt/homebrew/Cellar/go/1.23.4/libexec",
		"cmake kitware 3.31 /Applications/CMake.app/Contents",
		"gradle manual 9.9.2 /usr/local/gradle/gradle-9.9.2",
		"gradle macports 9.9.3 /opt/local/share/java/gradle",
		"gradle homebrew 9.9.1 /opt/homebrew/Cellar/gradle/9.9.1/libexec",
	})
}
