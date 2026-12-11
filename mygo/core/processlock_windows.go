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

package core

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// lockFolder locks nothing: Windows locks no folder. A file of the computer
// stands for it (see lockOnMachine), and the file beside it does for the machines
// that share it (see lockBeside).
func (l *ProcessLock) lockFolder(context.Context) (bool, error) { return false, nil }

// machineLockFolder is `%ProgramData%\vfox-plus\locks`, the folder of the files
// of the computer that stand for folders. The users of the computer share it: each
// may make a file in it, and lock those of the others, which they may read. It is
// empty where the system does not say where ProgramData is.
func machineLockFolder() string {
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData, _ = windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	}
	if !filepath.IsAbs(programData) {
		return ""
	}
	return filepath.Join(programData, "vfox-plus", "locks")
}

// finalPath is the path that directory leads to, with every link, junction and
// mapped drive resolved.
func finalPath(directory string) (string, error) {
	folder, err := os.Open(directory) //nolint:gosec // A data directory of vfox.
	if err != nil {
		return "", err
	}
	defer func() { _ = folder.Close() }()
	buffer := make([]uint16, windows.MAX_PATH)
	for {
		length, err := windows.GetFinalPathNameByHandle(windows.Handle(folder.Fd()), &buffer[0], uint32(len(buffer)), 0) //nolint:gosec // The length of a path.
		if err != nil {
			return "", &fs.PathError{Op: "resolve", Path: directory, Err: err}
		}
		if int(length) < len(buffer) {
			buffer = buffer[:length]
			break
		}
		buffer = make([]uint16, length+1)
	}
	path := windows.UTF16ToString(buffer)
	if share, ok := strings.CutPrefix(path, `\\?\UNC\`); ok {
		return `\\` + share, nil
	}
	return strings.TrimPrefix(path, `\\?\`), nil
}

// directoryIdentity are the index and the volume of the file of the directory at
// path.
func directoryIdentity(path string) (index, volume uint64, err error) {
	folder, err := os.Open(path) //nolint:gosec // A data directory of vfox.
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = folder.Close() }()
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(folder.Fd()), &info); err != nil {
		return 0, 0, &fs.PathError{Op: "stat", Path: path, Err: err}
	}
	return uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow), uint64(info.VolumeSerialNumber), nil
}
