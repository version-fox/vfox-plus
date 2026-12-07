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

//go:build windows

package core

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// HideConsole keeps a child from opening a console window. The application is a
// program of the window subsystem, which has no console for a child to share, so
// that Windows would open one, which flashes on the screen, for every console
// program that it runs, such as vfox, wsl.exe, docker.exe or cloudflared.
func HideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// newSession does nothing: a child of Windows has no terminal of the application
// to ask in (see ProcessOptions.NewSession).
func newSession(*exec.Cmd) {}

// killProcess kills the process. Windows has no SIGTERM; vfox treats this
// like an interrupted install and the next install cleans up (see
// docs/en/dev/vfox-cli-contract.md#cancelling).
func killProcess(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// platformExitCode maps an ExitError to an exit code.
func platformExitCode(exit *exec.ExitError) int {
	return exit.ExitCode()
}

// processTree is a job of Windows, which holds a process and every process that
// it starts.
type processTree struct {
	mu  sync.Mutex
	job windows.Handle
}

// startProcess starts cmd; where tree is set, in a job of its own, which it joins
// before it runs, so that every process that it starts joins it too, whatever
// becomes of those between: the runtime of MSYS, of the ssh of Git, puts one
// between ssh and a program that it starts. Where there is no job, cmd starts as
// any other, and is killed alone.
func startProcess(cmd *exec.Cmd, tree bool) (*processTree, error) {
	if !tree {
		return nil, cmd.Start()
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, cmd.Start()
	}
	return startInJob(cmd, job, false)
}

// startInJob starts cmd suspended, puts it into job, which it owns from here on, and lets the process run. Where the process
// cannot be put into the job it runs without it, and the tree is nil, unless the job is required: then it is killed, and the
// start fails.
func startInJob(cmd *exec.Cmd, job windows.Handle, required bool) (*processTree, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	t := &processTree{job: job}
	pid := uint32(cmd.Process.Pid) //nolint:gosec // An ID of a process.
	if err := assign(job, pid); err != nil {
		if required {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.close()
			return nil, fmt.Errorf("putting %s into a job: %w", cmd.Path, err)
		}
		t.close()
		t = nil
	}
	if err := resume(pid); err != nil {
		t.kill()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.close()
		return nil, fmt.Errorf("starting %s: %w", cmd.Path, err)
	}
	return t, nil
}

// startBound starts cmd in a job that ends every process in it once the last handle to the job is closed. The application
// holds the only handle, and the system closes the handles of a process that ends, however it ends: killed, crashed or quit.
// The tasks have jobs without that limit, which leave the processes alone when the handle is closed (startProcess).
func startBound(cmd *exec.Cmd) (*BoundProcess, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("making a job for %s: %w", cmd.Path, err)
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil { //nolint:gosec // G103: the call reads the limits through the address.
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("making a job for %s: %w", cmd.Path, err)
	}
	tree, err := startInJob(cmd, job, true)
	if err != nil {
		return nil, err
	}
	return &BoundProcess{wait: func() error {
		err := cmd.Wait()
		// What the process left running goes with the job.
		tree.close()
		return err
	}}, nil
}

// assign puts the process pid into job.
func assign(job windows.Handle, pid uint32) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(process) }()
	return windows.AssignProcessToJobObject(job, process)
}

// resume lets the process pid, which was started suspended, run.
func resume(pid uint32) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	entry := windows.ThreadEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	resumed := false
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		_, err = windows.ResumeThread(thread)
		_ = windows.CloseHandle(thread)
		if err != nil {
			return err
		}
		resumed = true
	}
	if !resumed {
		return fmt.Errorf("no thread of the process to resume: %w", err)
	}
	return nil
}

// kill ends every process of the tree, and reports whether it did.
func (t *processTree) kill() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.job != 0 && windows.TerminateJobObject(t.job, 1) == nil
}

// close lets go of the job; the processes in it that still run go on, unless the job ends them
// with its last handle (startBound).
func (t *processTree) close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.job != 0 {
		_ = windows.CloseHandle(t.job)
		t.job = 0
	}
}
