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

package env

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// flood is a program that reaches into an environment and writes without end: the line of the wrapper, and then
// base64 on standard output, a MiB at a time, until it is killed. It waits to be killed once it has written most bytes,
// as a command does whose output nobody reads.
type flood struct {
	most int

	mu      sync.Mutex
	written int
	killed  chan struct{}
}

func (f *flood) Run(string, []string, core.ProcessOptions) (core.ProcessOutput, error) {
	return core.ProcessOutput{}, errors.New("the flood is started, not run")
}

func (f *flood) Start(_ string, _ []string, _ core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	process := &floodProcess{flood: f, ended: make(chan struct{})}
	go func() {
		defer close(process.ended)
		listener.Stderr([]byte(marker + "42\n"))
		chunk := bytes.Repeat([]byte("QUFB"), 1<<18)
		for {
			f.mu.Lock()
			full := f.written+len(chunk) > f.most
			if !full {
				f.written += len(chunk)
			}
			f.mu.Unlock()
			if full {
				<-f.killed
				return
			}
			select {
			case <-f.killed:
				return
			default:
			}
			listener.Stdout(chunk)
		}
	}()
	return process, nil
}

type floodProcess struct {
	flood *flood
	ended chan struct{}
	kill  sync.Once
}

func (p *floodProcess) Wait() int {
	<-p.ended
	return 143
}

func (p *floodProcess) Kill() { p.kill.Do(func() { close(p.flood.killed) }) }

// A tree that is larger than Tree reads is not read to its end, into memory, and found too large only then: the
// command that packs it is ended once it has written more than Tree reads, which is not kept. A large folder in the
// lib of a plugin took as much memory as it had bytes, and a command that went on writing held Tree until the time of a
// look into the environment was over.
func TestATreeThatIsTooLargeIsNotReadToItsEnd(t *testing.T) {
	program := &flood{most: 2 * maxArchive, killed: make(chan struct{})}
	const patience = 20 * time.Second
	files := remoteFiles{&remoteRunner{transport: transport{
		runner: program, program: "env", prefix: []string{}, directory: "/", patience: patience,
	}}}
	started := time.Now()
	_, err := files.Tree("/plugin", "lib")
	if err == nil || !strings.Contains(err.Error(), "/plugin is too large") {
		t.Errorf("got %v after %v", err, time.Since(started))
	}
	if took := time.Since(started); took >= patience {
		t.Errorf("Tree waited for the command for %v", took)
	}
	select {
	case <-program.killed:
	default:
		t.Error("the command was not ended")
	}
}
