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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// repositoryRoot is the root of the repository, from the directory of this package.
var repositoryRoot = filepath.Join("..", "..", "..", "..")

// appendLine adds a line to a file of the repository of a test.
func appendLine(t *testing.T, path, line string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(content, []byte(line+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The base image copies a script of the repository into itself, and is tagged by what it is made of: a
// maintainer who fixes the script and runs the sandbox gets an image that has the fix. Before, the tag was that
// of the Dockerfile and of the Go files of the tooling, so that a line added to the script left the tag as it was,
// and the sandbox went on with the image that had the old script.
func TestTheTagOfTheBaseImageFollowsTheScriptThatItCopies(t *testing.T) {
	s := fakeRepo(t)
	asCheckedIn, err := s.baseImage()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := s.baseImage(); again != asCheckedIn {
		t.Fatalf("the tag of an image that did not change is %q, then %q", asCheckedIn, again)
	}
	implAsCheckedIn, _ := s.implImage()

	appendLine(t, filepath.Join(s.repo, "shared", "scripts", "download-release-asset.sh"), "echo a line more")
	afterTheScript, err := s.baseImage()
	if err != nil {
		t.Fatal(err)
	}
	if afterTheScript == asCheckedIn {
		t.Errorf("a line added to the script that the image copies leaves the tag as it was: %s", asCheckedIn)
	}
	// The image of the implementation is built on the base image, and follows it.
	if impl, _ := s.implImage(); impl == implAsCheckedIn {
		t.Errorf("the image of the implementation is not rebuilt when the script of the base image changes: %s", impl)
	}

	// What the image neither copies nor runs does not rebuild it.
	if err := os.WriteFile(filepath.Join(s.repo, "shared", "scripts", "other.sh"), []byte("echo other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if other, _ := s.baseImage(); other != afterTheScript {
		t.Errorf("a script that the image does not copy changes the tag: %s, then %s", afterTheScript, other)
	}

	// The Dockerfile counts as before.
	appendLine(t, filepath.Join(s.repo, "shared", "sandbox", "base.Dockerfile"), "# touched")
	if touched, _ := s.baseImage(); touched == afterTheScript || touched == asCheckedIn {
		t.Errorf("a changed Dockerfile leaves the tag as it was: %s", touched)
	}
}

// copyInstruction is a COPY or an ADD of a Dockerfile, with what follows it.
var copyInstruction = regexp.MustCompile(`(?mi)^[ \t]*(?:COPY|ADD)\b(.*)$`)

// The list of the files that the tag follows has to name every file that the Dockerfile copies, and no file
// that is not there: a COPY that is added to the Dockerfile and not to the list is the fault of the script,
// again, for the next file. The form that this test reads is the one that the Dockerfile has,
// `COPY [--option] <source> <destination>`; another form fails it, so that whoever writes one reads the list.
func TestTheTagOfTheBaseImageFollowsEveryFileThatItsDockerfileCopies(t *testing.T) {
	dockerfile, err := os.ReadFile(filepath.Join(repositoryRoot, "shared", "sandbox", "base.Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	// The context of the build is shared/, which is where the sources are.
	copied := []string{"shared/sandbox/base.Dockerfile"}
	for _, match := range copyInstruction.FindAllStringSubmatch(string(dockerfile), -1) {
		var words []string
		for _, word := range strings.Fields(match[1]) {
			if !strings.HasPrefix(word, "--") {
				words = append(words, word)
			}
		}
		source := ""
		if len(words) == 2 {
			source = words[0]
		}
		if source == "" || strings.ContainsAny(source, "*?[<$\"{") || strings.Contains(match[1], "--from") {
			t.Errorf("%q is a form of COPY that this test does not read: make it read it, and name what it copies in baseImageFiles", strings.TrimSpace(match[0]))
			continue
		}
		copied = append(copied, "shared/"+strings.TrimPrefix(source, "./"))
	}
	if len(copied) < 2 {
		t.Fatalf("the Dockerfile of the base image copies nothing, and baseImageFiles names %v: has it changed so that this test reads nothing?", baseImageFiles)
	}
	for _, name := range copied {
		if !slices.Contains(baseImageFiles, name) {
			t.Errorf("the base image is made of %s, which its tag does not follow: add it to baseImageFiles", name)
		}
	}
	for _, name := range baseImageFiles {
		if !slices.Contains(copied, name) {
			t.Errorf("baseImageFiles names %s, which the Dockerfile of the base image does not copy", name)
		}
		if _, err := os.Stat(filepath.Join(repositoryRoot, filepath.FromSlash(name))); err != nil {
			t.Errorf("baseImageFiles names %s: %v", name, err)
		}
	}
}
