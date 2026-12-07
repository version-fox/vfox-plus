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

// Reading the startup files of shells, whatever they are encoded in.

package shells

import (
	"errors"
	"io/fs"
	"sync"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// maxStartupFile is the largest startup file that is read.
const maxStartupFile = 1 << 20

// startupFile is what a startup file says.
type startupFile struct {
	path   string
	exists bool
	// text is its content, and as how the file writes it: Windows PowerShell writes
	// UTF-16 with a byte order mark where it appends to a profile with `>>`, which
	// what the application appends has to follow.
	text string
	as   core.TextEncoding
	// err is why the file cannot be read, nil for a missing one.
	err error
}

// fileOf is what reading the file at path answered.
func fileOf(path string, content []byte, err error) startupFile {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return startupFile{path: path}
	case err != nil:
		return startupFile{path: path, exists: true, err: err}
	}
	text, as, err := core.DecodeText(content)
	return startupFile{path: path, exists: true, text: text, as: as, err: err}
}

// startupFiles are the startup files of a machine, each read once.
type startupFiles struct {
	files core.Files
	// listed names the files of a folder: the disk of the machine of the
	// application, or what the script of another machine found.
	listed func(directory string) []string

	mu    sync.Mutex
	known map[string]startupFile
}

// newStartupFiles are the startup files that files reads and listed lists.
func newStartupFiles(files core.Files, listed func(string) []string) *startupFiles {
	return &startupFiles{files: files, listed: listed, known: map[string]startupFile{}}
}

// read is the file at path, read from the machine unless it is known.
func (s *startupFiles) read(path string) startupFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, ok := s.known[path]
	if !ok {
		content, err := s.files.ReadFile(path, maxStartupFile)
		file = fileOf(path, content, err)
		s.known[path] = file
	}
	return file
}

// keep makes file known, so that it is not read from the machine again.
func (s *startupFiles) keep(file startupFile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known[file.path] = file
}
