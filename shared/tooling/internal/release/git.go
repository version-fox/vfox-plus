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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Git is a checkout, read through the git command and the file system.
type Git struct {
	Dir string
}

// git runs git in the checkout, and returns its standard output.
func (g Git) git(args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", g.Dir}, args...)...).Output()
	return string(out), err
}

// TagExists reports whether the tag exists.
func (g Git) TagExists(tag string) (bool, error) {
	_, err := g.git("rev-parse", "-q", "--verify", "refs/tags/"+tag)
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil // rev-parse exits with 1 when the tag is not there
	}
	return false, err
}

// Tags lists the tags whose names start with v.
func (g Git) Tags() ([]string, error) {
	out, err := g.git("tag", "--list", "v*")
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// ReadFile reads a file of the checkout, by its path from the root.
func (g Git) ReadFile(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(g.Dir, filepath.FromSlash(path)))
	return string(data), err
}

// Commit resolves a revision to the object name of its commit.
func (g Git) Commit(revision string) (string, error) {
	out, err := g.git("rev-parse", "--verify", "--end-of-options", revision+"^{commit}")
	if err != nil {
		return "", described(err)
	}
	return strings.TrimSpace(out), nil
}

// FirstParents lists a commit and its ancestors along the first parents, newest first, at most limit of them.
func (g Git) FirstParents(commit string, limit int) ([]string, error) {
	out, err := g.git("rev-list", "--first-parent", "--max-count="+strconv.Itoa(limit), commit)
	if err != nil {
		return nil, described(err)
	}
	return strings.Fields(out), nil
}

// Subject is the first line of the message of a commit.
func (g Git) Subject(commit string) (string, error) {
	out, err := g.git("log", "-1", "--format=%s", commit)
	if err != nil {
		return "", described(err)
	}
	return strings.TrimRight(out, "\n"), nil
}

// Changed lists the files that a commit changes against its first parent and that match one of the pathspecs, or all of
// them without a pathspec. A rename is the removal of the old file and the addition of the new one.
func (g Git) Changed(commit string, pathspecs []string) ([]string, error) {
	parents, err := g.git("rev-parse", commit+"^@")
	if err != nil {
		return nil, described(err)
	}
	args := []string{"diff", "--name-only", "-z", "--no-renames", commit + "^1", commit}
	if strings.TrimSpace(parents) == "" {
		// The first commit of the history adds all of its files.
		args = []string{"diff-tree", "--root", "-r", "--no-commit-id", "--name-only", "-z", "--no-renames", commit}
	}
	args = append(append(args, "--"), pathspecs...)
	out, err := g.git(args...)
	if err != nil {
		return nil, described(err)
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
}

// ReadFileAt reads a file as a commit has it, by its path from the root.
func (g Git) ReadFileAt(commit, path string) (string, error) {
	out, err := g.git("show", commit+":"+path)
	if err != nil {
		return "", described(err)
	}
	return out, nil
}

// described adds to an error of git what git said.
func described(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return fmt.Errorf("git: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	return fmt.Errorf("git: %w", err)
}
