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

package fakevfox

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

// LogVariable names the file that the fake vfox appends a line to for each of its invocations, as JSON (Call): where it was
// run and with which arguments. The fake keeps no state of what `use` does or of the folder that a command ran in, and keeps what
// it is asked to add, remove, install and uninstall only where VFOX_PLUS_FAKE_STATE names a file (state.go), so what the
// application asked of it, and in which folder, is what the end-to-end scenarios check of a command that changes things
// (`vfox use --project` of each project of a group, the commands of a plan and what undoes them). Without the variable it records
// nothing.
const LogVariable = "VFOX_PLUS_FAKE_LOG"

// Call is an invocation of the fake vfox, as the file of LogVariable records it.
type Call struct {
	// Dir is the working directory of the invocation: the folder of the project for a command that is about one.
	Dir string `json:"dir"`
	// Args are the arguments after the name of the program.
	Args []string `json:"args"`
}

// Is reports whether the call is of the command that is named, such as use or install, with the arguments that follow it.
func (c Call) Is(command string, rest ...string) bool {
	return len(c.Args) >= 1+len(rest) && c.Args[0] == command && slices.Equal(c.Args[1:1+len(rest)], rest)
}

// recordCall appends the invocation to the file of LogVariable, if the variable names one. A line is written whole in one
// call, so that invocations that run together leave whole lines.
func recordCall(args []string) {
	path := os.Getenv(LogVariable)
	if path == "" {
		return
	}
	dir, _ := os.Getwd()
	line, err := json.Marshal(Call{Dir: dir, Args: args})
	if err != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // The file of the scenario that asked for the log.
	if err != nil {
		return
	}
	_, _ = file.Write(append(line, '\n'))
	_ = file.Close()
}

// ReadCalls reads the calls that the file at path records, in the order that they were made; a file that is not there holds
// none.
func ReadCalls(path string) ([]Call, error) {
	file, err := os.Open(path) //nolint:gosec // The file of the scenario that asked for the log.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var calls []Call
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var call Call
		if err := json.Unmarshal(scanner.Bytes(), &call); err != nil {
			return calls, fmt.Errorf("the log of the fake vfox has a line that is no call: %w", err)
		}
		calls = append(calls, call)
	}
	return calls, scanner.Err()
}
