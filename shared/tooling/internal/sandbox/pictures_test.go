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

package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/runtask"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/screenshots"
)

// volumeOf is what the container of a `docker run` has mounted at the path.
func volumeOf(t *testing.T, args []string, path string) string {
	t.Helper()
	for i, arg := range args {
		if arg == "--volume" && (strings.HasSuffix(args[i+1], ":"+path) || strings.Contains(args[i+1], ":"+path+":")) {
			source, _, _ := strings.Cut(args[i+1], ":")
			return source
		}
	}
	t.Fatalf("nothing is mounted at %s in %v", path, args)
	return ""
}

func TestThePicturesAreTakenInTheImageOfAGNOMEShell(t *testing.T) {
	t.Setenv("SANDBOX_UBUNTU_MIRROR", "http://mirror.example/ubuntu/")
	s := fakeRepo(t)
	gnome, err := s.gnomeImage()
	if err != nil || !strings.HasPrefix(gnome, "vfox-plus-sandbox-gnome:") {
		t.Fatalf("the image of the GNOME Shell is %q: %v", gnome, err)
	}
	fake := &fakeDocker{images: map[string]bool{}}
	fake.onRun = func(args []string) error {
		switch {
		case args[0] == "build":
			fake.images[gnome] = true
		case slices.Contains(args, gnome):
			// The container of the shell writes the pictures.
			return os.WriteFile(filepath.Join(volumeOf(t, args, "/out"), "overview.png"), []byte("png"), 0o644)
		}
		return nil
	}
	fake.install(t)
	if err := s.pictures(); err != nil {
		t.Fatal(err)
	}

	var tasks []string
	var shells [][]string
	for _, call := range fake.calls {
		switch {
		case call[0] == "build":
			want := []string{"build", "--tag", gnome, "--file", filepath.Join(s.repo, "shared", "sandbox", "gnome.Dockerfile"),
				"--build-arg=UBUNTU_MIRROR=http://mirror.example/ubuntu/", filepath.Join(s.repo, "shared", "sandbox")}
			if !reflect.DeepEqual(call, want) {
				t.Errorf("the image was built as\n%v\nwant\n%v", call, want)
			}
		case slices.Contains(call, gnome):
			shells = append(shells, call)
		case call[0] == "run":
			tasks = append(tasks, call[len(call)-1])
		}
	}
	// The build of what the pictures are taken with comes after the modules are fetched, and before the pictures.
	if want := []string{"deps", "screenshots-build"}; !reflect.DeepEqual(tasks, want) {
		t.Errorf("the tasks of the sandbox image were %v, want %v", tasks, want)
	}
	if !runtask.ValidTask("screenshots-build") {
		t.Error("the container side does not know the task that builds what the pictures are taken with")
	}
	// A session in the light style of the desktop and one in the dark style, into the same results: GTK 4 draws a window
	// with no theme once the style changes while it is open, so each style has a session of its own.
	if len(shells) != 2 {
		t.Fatalf("%d containers of the GNOME Shell were run, want two, one for each style: %v", len(shells), fake.calls)
	}
	results := filepath.Join(s.results, "screenshots")
	for i, dark := range []bool{false, true} {
		want := []string{
			"run", "--rm", "--network", "none",
			"--volume", s.repo + ":/src:ro",
			"--volume", filepath.Join(s.results, "screenshots-build") + ":/build:ro",
			"--volume", results + ":/out",
			"--workdir", "/src",
		}
		want = append(want, s.config.runOptions...)
		want = append(want, gnome, "/build/vfxtool", "gnome-session")
		want = append(want, screenshots.SessionArguments(dark)...)
		want = append(want, "/build/vfxtool", "screenshots", "/out", "/build/vfox-plus-e2e")
		if !slices.Contains(want, "--monitor") || !slices.Contains(want, "org.gnome.mutter:auto-maximize=false") {
			t.Fatalf("the shell is not given a monitor and the settings of the pictures: %v", want)
		}
		if !reflect.DeepEqual(shells[i], want) {
			t.Errorf("the shell of the dark style %v was run as\n%v\nwant\n%v", dark, shells[i], want)
		}
	}
	if reflect.DeepEqual(shells[0], shells[1]) {
		t.Error("the two sessions of the pictures are the same, not one in each style")
	}
	if _, err := os.Stat(filepath.Join(results, "overview.png")); err != nil {
		t.Errorf("the picture is not in the results: %v", err)
	}
	if info, err := os.Stat(results); err != nil || info.Mode().Perm() != 0o777 {
		t.Errorf("the results are not open to the user of the container: %v %v", info, err)
	}
}

func TestTheImageOfTheGNOMEShellIsBuiltWhenItsDockerfileChanges(t *testing.T) {
	s := fakeRepo(t)
	image, err := s.gnomeImage()
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeDocker{images: map[string]bool{image: true}}
	fake.install(t)
	if err := s.ensureGnomeImage(); err != nil || len(fake.calls) != 0 {
		t.Fatalf("an image that is there is built again: %v %v", err, fake.calls)
	}
	dockerfile := filepath.Join(s.repo, "shared", "sandbox", "gnome.Dockerfile")
	if err := os.WriteFile(dockerfile, []byte("FROM ubuntu\nRUN install yaru\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.ensureGnomeImage(); err != nil || len(fake.calls) != 1 || fake.calls[0][0] != "build" {
		t.Fatalf("an image of an older Dockerfile is not built again: %v %v", err, fake.calls)
	}
	if changed, _ := s.gnomeImage(); changed == image {
		t.Error("the tag of the image does not follow its Dockerfile")
	}
}

func TestNoPicturesIsAFailureOfTheCommand(t *testing.T) {
	s := fakeRepo(t)
	gnome, _ := s.gnomeImage()
	fake := &fakeDocker{images: map[string]bool{gnome: true}}
	fake.install(t)
	if err := s.pictures(); err == nil || !strings.Contains(err.Error(), "no pictures in "+filepath.Join(s.results, "screenshots")) {
		t.Errorf("a shell that took none: %v", err)
	}
	// A failure of any container ends it, and later ones are not run.
	failing := &fakeDocker{images: map[string]bool{gnome: true}, onRun: func([]string) error { return errors.New("boom") }}
	failing.install(t)
	if err := s.pictures(); err == nil || len(failing.calls) != 1 {
		t.Errorf("after a failure: %v, %v", err, failing.calls)
	}
}
