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

//go:build linux

package env_test

// The real vfox in real development containers, which the docker of this machine
// runs: with VFOX_PLUS_TEST_DOCKER_VFOX set to a vfox for Linux, the test makes
// a container of each image (VFOX_PLUS_TEST_DOCKER_IMAGES, separated by commas,
// else ALPINE_IMAGE and DEBIAN_IMAGE of mygo/versions.env, which CI tests with),
// and removes it when it is done. Every container that it makes has the label of
// this test, and it removes no other.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
)

const testLabel = "dev.vfox.vfox-plus.test"

// docker runs docker and returns what it prints to its standard output: what it
// says of an image that it pulls goes to its standard error.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	command := exec.Command("docker", args...) //nolint:gosec // The docker of the test.
	var said strings.Builder
	command.Stderr = &said
	output, err := command.Output()
	if err != nil {
		t.Fatalf("docker %s: %v: %s%s", strings.Join(args, " "), err, output, said.String())
	}
	return strings.TrimSpace(string(output))
}

// versionsEnv is mygo/versions.env, which pins what CI installs and runs, from the
// directory of this package.
const versionsEnv = "../../versions.env"

// dockerTestImages are the images that the test makes containers of: those of
// VFOX_PLUS_TEST_DOCKER_IMAGES, separated by commas, else ALPINE_IMAGE and
// DEBIAN_IMAGE of mygo/versions.env, by their digests, which CI hands the test
// (mygo.yml). So a run on a computer tests what CI tests, and no default of the
// test stays behind the pinned images, as alpine:3.24 did when they moved to 3.25.
func dockerTestImages(t *testing.T) []string {
	t.Helper()
	if images := os.Getenv("VFOX_PLUS_TEST_DOCKER_IMAGES"); images != "" {
		return strings.Split(images, ",")
	}
	data, err := os.ReadFile(versionsEnv)
	if err != nil {
		t.Fatal(err)
	}
	var images []string
	for _, name := range []string{"ALPINE_IMAGE", "DEBIAN_IMAGE"} {
		found := regexp.MustCompile(`(?m)^`+name+`=(\S+)\s*$`).FindAllStringSubmatch(string(data), -1)
		if len(found) != 1 {
			t.Fatalf("mygo/versions.env names %s %d times, want once", name, len(found))
		}
		images = append(images, found[0][1])
	}
	return images
}

// Without VFOX_PLUS_TEST_DOCKER_IMAGES the test makes containers of the images of
// mygo/versions.env, each by its digest, as CI does. This runs without Docker.
func TestTheDockerTestTakesThePinnedImages(t *testing.T) {
	t.Setenv("VFOX_PLUS_TEST_DOCKER_IMAGES", "")
	data, err := os.ReadFile(versionsEnv)
	if err != nil {
		t.Fatal(err)
	}
	pinned := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(name, "#") {
			pinned[name] = value
		}
	}
	want := []string{pinned["ALPINE_IMAGE"], pinned["DEBIAN_IMAGE"]}
	if got := dockerTestImages(t); !slices.Equal(got, want) {
		t.Errorf("without VFOX_PLUS_TEST_DOCKER_IMAGES the test makes containers of %q, want ALPINE_IMAGE and DEBIAN_IMAGE "+
			"of mygo/versions.env, %q", got, want)
	}
	for _, image := range want {
		if !strings.Contains(image, "@sha256:") {
			t.Errorf("mygo/versions.env names the image %q without its digest", image)
		}
	}
}

func TestDevelopmentContainersOfDocker(t *testing.T) {
	binary := os.Getenv("VFOX_PLUS_TEST_DOCKER_VFOX")
	if binary == "" {
		t.Skip("set VFOX_PLUS_TEST_DOCKER_VFOX to a vfox for Linux to test with real containers")
	}
	host := env.Host{Runner: core.OsProcessRunner{}, Environment: hostEnvironment(), OS: "linux"}
	for _, image := range dockerTestImages(t) {
		t.Run(image, func(t *testing.T) {
			project := filepath.Join(t.TempDir(), "my project")
			if err := os.MkdirAll(project, 0o700); err != nil {
				t.Fatal(err)
			}
			id := docker(t, "run", "--detach", "--label", testLabel,
				"--label", "devcontainer.local_folder="+project,
				"--label", `devcontainer.metadata=[{"remoteUser":"vfox","remoteEnv":{"PROJECT":"${containerWorkspaceFolder}"}}]`,
				"--volume", project+":/workspaces/my project", image, "sleep", "600")
			t.Cleanup(func() { docker(t, "rm", "--force", id) })
			if strings.HasPrefix(image, "alpine") {
				docker(t, "exec", id, "adduser", "-D", "vfox")
			} else {
				docker(t, "exec", id, "useradd", "--create-home", "vfox")
			}
			docker(t, "cp", binary, id+":/usr/local/bin/vfox")

			ctx := context.Background()
			discover := func() env.Environment {
				found, failures := env.Discover(ctx, host)
				for _, failure := range failures {
					t.Log(failure)
				}
				for _, e := range found {
					if e.Info().Project == project {
						return e
					}
				}
				t.Fatalf("the container is not listed: %v", found)
				return nil
			}
			environment := discover()
			info := environment.Info()
			if !info.Running || info.Name != "my project" || info.Kind != env.KindContainer {
				t.Errorf("info %+v", info)
			}
			connection, err := environment.Connect(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if connection.Platform.OS != "linux" || connection.Executable != "/usr/local/bin/vfox" ||
				connection.Directory != "/workspaces/my project" || connection.Workspace != connection.Directory ||
				connection.Environment["PROJECT"] != "/workspaces/my project" ||
				connection.Environment["HOME"] != "/home/vfox" {
				t.Fatalf("connection %+v", connection)
			}
			if inside, ok := connection.TargetPath(ctx, filepath.Join(project, "a b")); !ok || inside != "/workspaces/my project/a b" {
				t.Errorf("target path %q %v", inside, ok)
			}
			// The volume of the project belongs to the user of this machine, whom a
			// rootless engine gives another one than vfox runs as.
			docker(t, "exec", id, "chmod", "0777", "/workspaces/my project")
			exerciseVfox(t, environmentTest{
				connection: connection,
				copy:       func(local, inside string) { docker(t, "cp", local, id+":"+inside) },
				project:    project, inside: "/workspaces/my project",
			})

			// A stopped container is listed as such, and starts on request only.
			docker(t, "stop", "--time", "1", id)
			stopped := discover()
			if stopped.Info().Running || stopped.Info().ID != info.ID {
				t.Errorf("info %+v", stopped.Info())
			}
			if _, err := stopped.Connect(ctx); err == nil || !strings.Contains(err.Error(), "not running") {
				t.Errorf("got %v", err)
			}
			if err := stopped.Start(ctx); err != nil {
				t.Fatal(err)
			}
			if !discover().Info().Running {
				t.Error("the container did not start")
			}
		})
	}
}
