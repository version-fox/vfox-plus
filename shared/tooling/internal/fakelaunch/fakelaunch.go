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

// Package fakelaunch is the stand-in for the programs that the application starts on the computer of the person, outside of
// vfox: the terminal of *Open terminal here* and the editor of *Open in editor*. The end-to-end scenarios put a copy of vfxtool
// under the name of the terminal (x-terminal-emulator, which the application finds on its PATH) and of the editor (the command
// that the settings name), and give the application the variable EnvLog: run under any other name than its own, with the
// variable set, vfxtool does not run a command, it appends a line to that file, as JSON (Launch), and ends. The scenario reads
// the file to see which program the application started, with which arguments and in which folder.
package fakelaunch

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// EnvLog names the file that a launched stand-in appends its line to. The scenarios set it for the application, whose children
// inherit it; the process of the scenario does not have it.
const EnvLog = "VFOX_PLUS_FAKE_LAUNCH_LOG"

// ToolName is the name that vfxtool has, which is no stand-in for anything.
const ToolName = "vfxtool"

// Launch is a program that the application started, as the stand-in recorded it.
type Launch struct {
	// Program is the name that the program was started under, without its folder and without the extension of Windows.
	Program string `json:"program"`
	// Args are the arguments that it was given.
	Args []string `json:"args"`
	// Dir is the folder that it was started in.
	Dir string `json:"dir"`
}

// Name is the name that a program is started under, without its folder and without the extension of Windows.
func Name(program string) string {
	name := filepath.Base(strings.ReplaceAll(program, `\`, "/"))
	if strings.EqualFold(filepath.Ext(name), ".exe") {
		name = name[:len(name)-len(filepath.Ext(name))]
	}
	return name
}

// IsStandIn tells whether a program that was started under the name program is to record its launch: the file of EnvLog is
// named, and the name is not that of vfxtool.
func IsStandIn(program string) bool {
	return os.Getenv(EnvLog) != "" && Name(program) != ToolName
}

// Run records the launch of the stand-in that was started under the name program with args.
func Run(program string, args []string) error {
	path := os.Getenv(EnvLog)
	if path == "" {
		return fmt.Errorf("%s names no file to record in", EnvLog)
	}
	dir, _ := os.Getwd()
	line, err := json.Marshal(Launch{Program: Name(program), Args: args, Dir: dir})
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // The file of the scenario that asked for the record.
	if err != nil {
		return err
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// Read reads the launches that the file at path records, in the order that they were made; a file that is not there holds none.
func Read(path string) ([]Launch, error) {
	file, err := os.Open(path) //nolint:gosec // The file of the scenario that asked for the record.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var launches []Launch
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var launch Launch
		if err := json.Unmarshal(scanner.Bytes(), &launch); err != nil {
			return launches, fmt.Errorf("the record of the launches has a line that is no launch: %w", err)
		}
		launches = append(launches, launch)
	}
	return launches, scanner.Err()
}
