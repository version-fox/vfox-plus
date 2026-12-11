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

package vfox_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// A vfox that a project file keeps busy, here one that waits for a process of
// its own, is ended at the deadline of the query, with what it started: a reload
// of the projects after each task piled up one such vfox before.
func TestAVfoxThatDoesNotAnswerIsEndedWithWhatItStarted(t *testing.T) {
	directory := t.TempDir()
	pids := filepath.Join(directory, "pids")
	executable := filepath.Join(directory, "vfox")
	script := "#!/bin/sh\necho $$ > \"$VFOX_PLUS_PIDS\"\nsleep 30 &\necho $! >> \"$VFOX_PLUS_PIDS\"\nwait\n"
	if err := os.WriteFile(executable, []byte(script), 0o700); err != nil { //nolint:gosec // A program of the test.
		t.Fatal(err)
	}
	config := vfox.DefaultLaunchConfig()
	config.Executable = executable
	config.BaseEnvironment = map[string]string{"PATH": "/usr/bin:/bin", "VFOX_PLUS_PIDS": pids}
	config.QueryTimeout = 500 * time.Millisecond
	cli := vfox.NewClient(core.OsProcessRunner{}, config)
	started := time.Now()
	_, err := cli.CurrentIn(directory)
	var timeout *vfox.TimeoutError
	if took := time.Since(started); !errors.As(err, &timeout) || took > 5*time.Second {
		t.Fatalf("%v after %v", err, took)
	}
	content, err := os.ReadFile(pids) //nolint:gosec // A file of the test.
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(content))
	if len(fields) != 2 {
		t.Fatalf("%q", content)
	}
	for _, field := range fields {
		pid, err := strconv.Atoi(field)
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for syscall.Kill(pid, 0) == nil {
			if time.Now().After(deadline) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Errorf("the process %d still runs", pid)
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}
