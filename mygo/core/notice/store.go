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

package notice

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"

	"github.com/version-fox/vfox-plus/mygo/internal/atomicfile"
)

// Store keeps the journals of the environments between runs, by the ID of the environment.
type Store interface {
	// Load returns the entries kept for environment: none for one that has none, and for a store that cannot be read.
	Load(environment string) []Entry
	// Save keeps entries for environment, in place of what was kept.
	Save(environment string, entries []Entry) error
}

// storeSchema is the version of the file that FileStore writes.
const storeSchema = 1

// storeFile is what the file of a FileStore holds.
type storeFile struct {
	Schema       int                `json:"schema"`
	Environments map[string][]Entry `json:"environments"`
}

// FileStore keeps the journals in one JSON file, which is replaced as a whole (so that a crash leaves the old content or the
// new one). A file that cannot be read, such as one that a later version of the application wrote, holds nothing: the
// notices are what the person did not mark as read, and are found again.
type FileStore struct {
	// Path is the file, in the folder of the settings. Its folder is made where it is missing.
	Path string

	mu sync.Mutex
}

// Load implements Store.
func (s *FileStore) Load(environment string) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, err := s.read()
	if err != nil {
		return nil
	}
	return content.Environments[environment]
}

// Save implements Store. It fails, and writes nothing, when the file cannot be
// read for a reason other than its absence: the entries of the other
// environments in it would otherwise be lost.
func (s *FileStore) Save(environment string, entries []Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, err := s.read()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		delete(content.Environments, environment)
	} else {
		content.Environments[environment] = entries
	}
	if len(content.Environments) == 0 {
		if err := os.Remove(s.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	encoded, err := json.MarshalIndent(content, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(s.Path, append(encoded, '\n'), atomicfile.Options{Perm: 0o600, DirPerm: 0o700})
}

// read reads the file. It is empty where it is missing or holds what this version
// cannot use, but a read that fails for any other reason is an error, so that a
// save never replaces the file with less than it holds. The caller holds the lock.
func (s *FileStore) read() (storeFile, error) {
	empty := storeFile{Schema: storeSchema, Environments: map[string][]Entry{}}
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return storeFile{}, err
	}
	var content storeFile
	if err := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))).Decode(&content); err != nil ||
		content.Schema != storeSchema {
		return empty, nil
	}
	if content.Environments == nil {
		content.Environments = map[string][]Entry{}
	}
	return content, nil
}
