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
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// The wrapper runs a command inside an environment that a program such as
// wsl.exe or docker reaches into. It says which process it is, which the command
// keeps, so that it can be asked to end; changes into the directory; reads the
// changes of the environment from its input, a line `NAME=value` or `-NAME` each,
// up to an empty line; and becomes the command, which reads the rest of the input
// when there is one. The values never appear on a command line, which every user
// of the machine can read, and need no quoting. Where setsid is there and the
// process does not lead a group of processes already, the command comes to lead
// one of its own, in a session of its own, so that what it starts can be ended
// with it (see ender).
//
// It is one line, for the command lines of Windows, and its variables have names
// that no environment uses, since it must not change them.
const wrapper = wrapperStart + wrapperEnvironment + wrapperEnd

// lockingWrapper is the wrapper of the vfox of a task
// (core.ProcessOptions.DataLock): the command becomes a shell that holds the locks
// of the data directories of vfox and runs it (see holder). Its first argument,
// before the command, is the script of that shell. The shell is the sh of the
// environment as it is before its variables are changed, which may leave none on
// its PATH.
const lockingWrapper = wrapperStart + `vfox_plus_holder=$1; shift; vfox_plus_shell=$(command -v sh); ` + wrapperEnvironment +
	`set -- "${vfox_plus_shell:-/bin/sh}" -c "$vfox_plus_holder" ` + wrapperName + ` "$@"; ` + wrapperEnd

// wrapperStart, wrapperEnvironment and wrapperEnd are the wrapper before, while
// and after the environment of the command is set.
const (
	wrapperStart       = `echo "` + marker + `$$" >&2; cd -- "$1" || exit 126; vfox_plus_input=$2; shift 2; `
	wrapperEnvironment = `while IFS= read -r vfox_plus_line; do case $vfox_plus_line in '') break ;; -*) unset "${vfox_plus_line#-}" ;; *) export "$vfox_plus_line" ;; esac; done; `
	wrapperEnd         = `if ! kill -0 -$$ 2>/dev/null && command -v setsid >/dev/null 2>&1; then set -- setsid "$@"; fi; ` +
		`if [ "$vfox_plus_input" = yes ]; then exec "$@"; fi; exec "$@" </dev/null`
)

// holder is the script of the shell that holds the locks of the data directories
// of vfox while it runs "$@", the vfox of a task and its arguments, with the
// environment that vfox gets: the folder of vfox in the home ($HOME/.version-fox
// where it is there, else $HOME/.vfox), VFOX_HOME, and storage.sdkPath, which
// vfox says, each where it is there and a whole path. The locks are those that
// the task queue takes for the computer, with flock(1), in the same order (see
// core.NewDataDirectoryLock and core.LockDataDirectories). First, for each folder
// once (`-ef`, as a link or a mount can name one twice), in the order of what
// they are, their inode and then their device: the folder itself, and the file
// `.vfox-plus.lock` inside a folder of vfox, never inside that of
// storage.sdkPath, which holds installations alone. Then, in the same order, the
// file beside a folder, `<folder>.vfox-plus.lock`, for that of storage.sdkPath,
// which other machines that share it see, and for a folder that could not be
// locked itself.
//
// It holds the locks on descriptors (3 to 8) that it closes for vfox, so that what
// vfox leaves running, such as a daemon that a plugin starts, holds none of them:
// they are released once vfox has ended. It waits for vfox in the foreground, and
// the SIGTERM that asks the command to end (see ender) waits for vfox too, so
// that the locks are not released while vfox cleans up. Meanwhile vfox alone
// writes to the standard error of the command, which it is given on descriptor 9:
// what the shell would say there of a signal that ended vfox, such as
// "Terminated" of dash and of the sh of BusyBox, is not of vfox. Where it takes no
// lock, it becomes vfox: an environment without flock, as macOS has none, has the
// lock next to the settings of the application only.
//
// A file that is missing is made as writable as the folder that it locks, as on
// the computer, and opened for reading where it may not be written; one that
// cannot be made, or locked, is done without. A folder that cannot be locked at
// all is said on a line `vfox-plus-unlocked <folder>`. Once it holds the locks it
// says `vfox-plus-locked`: a shell whose output was closed while it waited, as a
// lost SSH connection closes it, ends there, on the signal of the pipe, and runs
// nothing. Only that closes it: an application that is killed leaves its ssh
// running, with its connection, and `docker exec` keeps the output of a command
// open after its client has ended, so that a task that was waiting then runs once
// the locks are free, as one that is running goes on to its end. Each wait is in
// flock, which the ender ends with the shell, so that a task that is cancelled
// while it waits leaves nothing behind. It is one line, like the wrapper.
const holder = `vfox_plus_pad() { vfox_plus_number=$1; while [ ${#vfox_plus_number} -lt 20 ]; do vfox_plus_number=0$vfox_plus_number; done; }; ` +
	// The inode and the device of the folder $1, in vfox_plus_identity.
	`vfox_plus_identify() { set -f; set -- $({ stat -c '%i %d' -- "$1/" || stat -f '%i %d' -- "$1/" || ls -di -- "$1/"; } 2>/dev/null); set +f; ` +
	`vfox_plus_pad "${1:-0}"; vfox_plus_identity=$vfox_plus_number; ` +
	`case ${2-} in ''|*[!0-9]*) vfox_plus_pad 0 ;; *) vfox_plus_pad "$2" ;; esac; vfox_plus_identity=$vfox_plus_identity$vfox_plus_number; }; ` +
	// Adds the folder $1, a folder of vfox where $2 is not empty, to those to lock.
	`vfox_plus_add() { case $1 in /*) ;; *) return 0 ;; esac; [ -d "$1" ] || return 0; ` +
	`vfox_plus_i=0; while [ "$vfox_plus_i" -lt "$vfox_plus_count" ]; do vfox_plus_i=$((vfox_plus_i + 1)); eval "vfox_plus_seen=\$vfox_plus_folder$vfox_plus_i"; ` +
	`if [ "$1" -ef "$vfox_plus_seen" ]; then [ -n "$2" ] || eval "vfox_plus_own$vfox_plus_i="; return 0; fi; done; ` +
	`vfox_plus_count=$((vfox_plus_count + 1)); vfox_plus_identify "$1"; ` +
	`eval "vfox_plus_folder$vfox_plus_count=\$1; vfox_plus_own$vfox_plus_count=\$2; vfox_plus_key$vfox_plus_count=\$vfox_plus_identity"; }; ` +
	// Locks what the descriptor vfox_plus_fd is open on and keeps it, or closes it.
	`vfox_plus_take() { if flock "$vfox_plus_fd" 2>/dev/null; then vfox_plus_fd=$((vfox_plus_fd + 1)); return 0; fi; eval "exec $vfox_plus_fd>&-"; return 1; }; ` +
	// Locks the folder $1 itself.
	`vfox_plus_dir() { (: <"$1") 2>/dev/null || return 1; eval "exec $vfox_plus_fd<\"\$1\""; vfox_plus_take; }; ` +
	// Locks the file $1, made as writable as the folder $2.
	`vfox_plus_file() { case $(ls -ld -- "$2/" 2>/dev/null) in ????????w*) vfox_plus_mask=0 ;; ?????w*) vfox_plus_mask=2 ;; *) vfox_plus_mask=22 ;; esac; ` +
	`if (umask "$vfox_plus_mask"; : >>"$1") 2>/dev/null; then eval "exec $vfox_plus_fd>>\"\$1\""; elif [ -r "$1" ]; then eval "exec $vfox_plus_fd<\"\$1\""; else return 1; fi; ` +
	`vfox_plus_take; }; ` +
	// vfox is asked first: it makes its folder in the home where there is none.
	`if command -v flock >/dev/null 2>&1; then vfox_plus_count=0; ` +
	`vfox_plus_nl=$(printf '\nx'); vfox_plus_nl=${vfox_plus_nl%x}; ` +
	`vfox_plus_storage=$(cd / && "$1" config storage.sdkPath </dev/null 2>/dev/null) || vfox_plus_storage=; ` +
	`if [ -n "${HOME-}" ]; then vfox_plus_home=$HOME/.version-fox; [ -e "$vfox_plus_home" ] || vfox_plus_home=$HOME/.vfox; vfox_plus_add "$vfox_plus_home" yes; fi; ` +
	`if [ -n "${VFOX_HOME-}" ]; then vfox_plus_add "$VFOX_HOME" yes; fi; ` +
	`vfox_plus_add "${vfox_plus_storage##*"$vfox_plus_nl"}" ''; ` +
	// The folders in their order, in vfox_plus_sorted1 and on.
	`vfox_plus_sorted=0; while :; do vfox_plus_next=; vfox_plus_i=0; while [ "$vfox_plus_i" -lt "$vfox_plus_count" ]; do vfox_plus_i=$((vfox_plus_i + 1)); ` +
	`eval "vfox_plus_seen=\$vfox_plus_folder$vfox_plus_i; vfox_plus_identity=\$vfox_plus_key$vfox_plus_i"; ` +
	`if [ -n "$vfox_plus_seen" ] && { [ -z "$vfox_plus_next" ] || [ "$vfox_plus_identity" \< "$vfox_plus_first" ]; }; then vfox_plus_next=$vfox_plus_i; vfox_plus_first=$vfox_plus_identity; fi; done; ` +
	`[ -n "$vfox_plus_next" ] || break; vfox_plus_sorted=$((vfox_plus_sorted + 1)); ` +
	`eval "vfox_plus_sorted$vfox_plus_sorted=\$vfox_plus_folder$vfox_plus_next vfox_plus_mine$vfox_plus_sorted=\$vfox_plus_own$vfox_plus_next vfox_plus_folder$vfox_plus_next="; done; ` +
	// First each folder itself, and the file inside a folder of vfox.
	`vfox_plus_fd=3; vfox_plus_i=0; while [ "$vfox_plus_i" -lt "$vfox_plus_sorted" ]; do vfox_plus_i=$((vfox_plus_i + 1)); ` +
	`eval "vfox_plus_seen=\$vfox_plus_sorted$vfox_plus_i vfox_plus_inside=\$vfox_plus_mine$vfox_plus_i"; vfox_plus_got=; vfox_plus_beside=yes; ` +
	`if vfox_plus_dir "$vfox_plus_seen"; then vfox_plus_got=yes; [ -z "$vfox_plus_inside" ] || vfox_plus_beside=; fi; ` +
	`if [ -n "$vfox_plus_inside" ] && vfox_plus_file "$vfox_plus_seen/` + core.DataLockName + `" "$vfox_plus_seen"; then vfox_plus_got=yes; fi; ` +
	`eval "vfox_plus_got$vfox_plus_i=\$vfox_plus_got vfox_plus_beside$vfox_plus_i=\$vfox_plus_beside"; done; ` +
	// Then the files beside, which are waited for while no folder is left to lock.
	`vfox_plus_i=0; while [ "$vfox_plus_i" -lt "$vfox_plus_sorted" ]; do vfox_plus_i=$((vfox_plus_i + 1)); ` +
	`eval "vfox_plus_seen=\$vfox_plus_sorted$vfox_plus_i vfox_plus_got=\$vfox_plus_got$vfox_plus_i vfox_plus_beside=\$vfox_plus_beside$vfox_plus_i"; ` +
	`if [ -n "$vfox_plus_beside" ]; then vfox_plus_real=$(cd -P -- "$vfox_plus_seen" 2>/dev/null && pwd -P); ` +
	`if [ -n "${vfox_plus_real##*/}" ] && vfox_plus_file "$vfox_plus_real` + core.DataLockName + `" "$vfox_plus_seen"; then vfox_plus_got=yes; fi; fi; ` +
	`if [ -n "$vfox_plus_got" ]; then vfox_plus_held=yes; else printf '%s\n' "` + unlockedPrefix + `$vfox_plus_seen" >&2; fi; done; fi; ` +
	`echo ` + lockedLine + ` >&2 || exit 1; ` +
	`if [ -z "${vfox_plus_held-}" ]; then exec "$@"; fi; ` +
	// A shell, as dash, tells of a command that a signal ended while the redirections of that command are in place:
	// vfox runs in a subshell, so that what the shell says goes nowhere and what vfox writes goes to the command.
	`exec 9>&2 2>/dev/null; trap : TERM; (exec "$@" 2>&9 3>&- 4>&- 5>&- 6>&- 7>&- 8>&- 9>&-); exit $?`

// unlockedPrefix starts the line of the holder that names a folder that it did
// not lock, and lockedLine is the line that it writes once it holds the locks.
const (
	unlockedPrefix = "vfox-plus-unlocked "
	lockedLine     = "vfox-plus-locked"
)

// marker starts the line that the wrapper writes to standard error first, which
// ends with its process.
const marker = "vfox-plus-process "

// wrapperName is what the wrapper calls itself ($0).
const wrapperName = "vfox-plus"

// ender ends the command that the wrapper became inside an environment, the
// process $1: the group of processes that it leads, where it leads one, else it
// and the processes that it started, as ps lists them, the command first. It asks
// them to end with SIGTERM, and kills what still runs $2 tenths of a second later;
// it ends once they have, or two seconds after the kill. The command comes first,
// since a shell that waits for what it started ends by itself, with the code 0, once
// they have ended, if its own SIGTERM is behind theirs: a command that was asked to
// end ends by that, and not as one that was done. Each pause of a tenth lasts longer
// where a program is slow to start, as on the runners of macOS, so the waits
// stop by the clock as well, wherever `date +%s` tells it, with a second to spare
// for it counting whole seconds. It is one line, like the wrapper.
const ender = `vfox_plus_tree() { echo "$1"; for vfox_plus_child in $(ps -A -o pid= -o ppid= 2>/dev/null | awk -v parent="$1" '$2 == parent { print $1 }'); do vfox_plus_tree "$vfox_plus_child"; done; }; ` +
	`vfox_plus_runs() { for vfox_plus_target in $vfox_plus_targets; do kill -0 "$vfox_plus_target" 2>/dev/null && return 0; done; return 1; }; ` +
	`vfox_plus_await() { vfox_plus_left=$1; vfox_plus_cap=$(date +%s 2>/dev/null); if [ "$vfox_plus_cap" -gt 0 ] 2>/dev/null; then vfox_plus_cap=$((vfox_plus_cap + ($1 + 9) / 10 + 1)); else vfox_plus_cap=0; fi; ` +
	`while vfox_plus_runs; do [ "$vfox_plus_left" -gt 0 ] || return 1; [ "$vfox_plus_cap" -eq 0 ] || [ "$(date +%s)" -lt "$vfox_plus_cap" ] || return 1; ` +
	`if sleep 0.1 2>/dev/null; then vfox_plus_left=$((vfox_plus_left - 1)); else sleep 1; vfox_plus_left=$((vfox_plus_left - 10)); fi; done; }; ` +
	`if [ "$1" -gt 1 ] && kill -0 "-$1" 2>/dev/null; then vfox_plus_targets=-$1; else vfox_plus_targets=$(vfox_plus_tree "$1"); fi; ` +
	`kill -TERM $vfox_plus_targets 2>/dev/null; kill -CONT $vfox_plus_targets 2>/dev/null; ` +
	`vfox_plus_await "$2" || { kill -KILL $vfox_plus_targets 2>/dev/null; vfox_plus_await 20; }; exit 0`

// killGrace is how long a command that was asked to end may take before the
// program that reaches into the environment is ended too. Inside, what still runs
// halfway through it is killed.
const killGrace = 10 * time.Second

// transport is how a program of the machine of the application, or of a
// distribution, runs a command inside an environment.
type transport struct {
	// runner spawns the program, with environment, in directory.
	runner      core.ProcessRunner
	environment map[string]string
	directory   string
	// program is the program, and prefix what comes before the command inside:
	// `--distribution Ubuntu --exec` of wsl.exe, or `exec -i <container>` of
	// docker.
	program string
	prefix  []string
	// compose, when set, makes the arguments of the program that run argv
	// inside, instead of prefix and argv, such as those of ssh, which sends one
	// command that the login shell of the host reads.
	compose func(argv []string) []string
	// framed reports that what a command writes to standard output follows the
	// line outputMarker: what comes before it, such as what the startup files of
	// a login shell print, is dropped.
	framed bool
	// failure, when set, says why the program ended without the command, where
	// the wrapper did not run (ran is false), or took the command with it, such
	// as a connection that was lost; nil leaves the output to the caller.
	failure func(output core.ProcessOutput, ran bool) error
	// slots, when set, holds a token for each command that connects to the
	// environment, so that no more than its capacity connect at once.
	slots chan struct{}
	// before, when set, is asked before each command whether it may run, and
	// readies what it needs to.
	before func(ctx context.Context) error
	// holds, when set, reports that a command that connects keeps its slot until
	// it ends, as where each one takes a session of a shared connection.
	holds func() bool
	// patience, when set, is how long a short look into the environment may take,
	// instead of connectTimeout: as where a person may be asked to sign in.
	patience time.Duration
}

// limit is how long a short look into the environment may take.
func (t transport) limit() time.Duration {
	if t.patience > 0 {
		return t.patience
	}
	return connectTimeout
}

// limitOf is how long a short look into the environment that runner reaches may
// take.
func limitOf(runner core.ProcessRunner) time.Duration {
	if remote, ok := runner.(*remoteRunner); ok {
		return remote.transport.limit()
	}
	return connectTimeout
}

// allowed asks before whether a command may run.
func (t transport) allowed(ctx context.Context) error {
	if t.before == nil {
		return nil
	}
	return t.before(ctx)
}

// arguments are the arguments of the program that run argv inside.
func (t transport) arguments(argv ...string) []string {
	if t.compose != nil {
		return t.compose(argv)
	}
	return append(slices.Clone(t.prefix), argv...)
}

// enter waits for a slot of the transport, until ctx is done, and returns what
// frees it.
func (t transport) enter(ctx context.Context) (func(), error) {
	if t.slots == nil {
		return func() {}, nil
	}
	select {
	case t.slots <- struct{}{}:
		return sync.OnceFunc(func() { <-t.slots }), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (t transport) options(input []byte) core.ProcessOptions {
	return core.ProcessOptions{WorkingDirectory: t.directory, Environment: t.environment, Input: input}
}

// remoteRunner is a core.ProcessRunner that runs processes in an environment.
type remoteRunner struct {
	transport transport
	// native is the environment that a process inside gets when none is changed.
	native map[string]string
	// grace overrides killGrace in tests.
	grace time.Duration
}

var _ core.ProcessRunner = (*remoteRunner)(nil)

// command returns the arguments of the program and its input, for executable
// with args and options. A nil environment keeps that of the environment; an
// empty directory is the root. Where options ask for the locks of the data
// directories of vfox, the command runs under a shell that holds them (see
// lockingWrapper).
func (r *remoteRunner) command(executable string, args []string, options core.ProcessOptions) ([]string, []byte) {
	directory := options.WorkingDirectory
	if directory == "" {
		directory = "/"
	}
	input := "no"
	if options.Input != nil {
		input = "yes"
	}
	script, program := wrapper, []string{executable}
	if options.DataLock {
		script, program = lockingWrapper, []string{holder, executable}
	}
	argv := slices.Concat([]string{"sh", "-c", script, wrapperName, directory, input}, program, args)
	var stdin bytes.Buffer
	for _, line := range changes(r.native, options.Environment) {
		stdin.WriteString(line)
		stdin.WriteByte('\n')
	}
	stdin.WriteByte('\n')
	stdin.Write(options.Input)
	return r.transport.arguments(argv...), stdin.Bytes()
}

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// changes are the lines that turn the environment native into wanted: nothing
// for a nil one. A variable whose name a shell cannot set, and a value of
// several lines, are left as they are.
func changes(native, wanted map[string]string) []string {
	if wanted == nil {
		return nil
	}
	var lines []string
	for _, name := range slices.Sorted(maps.Keys(native)) {
		if _, ok := wanted[name]; !ok && variableName.MatchString(name) {
			lines = append(lines, "-"+name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		value := wanted[name]
		if old, ok := native[name]; ok && old == value {
			continue
		}
		if variableName.MatchString(name) && !strings.ContainsAny(value, "\n\r\x00") {
			lines = append(lines, name+"="+value)
		}
	}
	return lines
}

// outputMarker is the line that precedes, on standard output, what a command of
// a framed transport writes there.
const outputMarker = "vfox-plus-output\n"

// cutOutput drops what comes before the output of a command of a framed
// transport and reports whether the marker was found. The marker may follow other
// text on its line, which a startup file printed without ending it.
func cutOutput(stdout []byte) (rest []byte, found bool) {
	_, rest, found = bytes.Cut(stdout, []byte(outputMarker))
	return rest, found
}

// cutMarker finds the line of the wrapper in what a command wrote to standard
// error, and returns the process that it names and what follows it: what comes
// before is of the program that reaches into the environment, such as a warning
// of wsl.exe.
func cutMarker(stderr []byte) (process int, rest []byte, found bool) {
	for start := 0; start < len(stderr); {
		end := bytes.IndexByte(stderr[start:], '\n')
		if end < 0 {
			return 0, nil, false
		}
		line := strings.TrimRight(string(stderr[start:start+end]), "\r")
		if number, ok := strings.CutPrefix(line, marker); ok {
			if process, err := strconv.Atoi(number); err == nil && process > 0 {
				return process, stderr[start+end+1:], true
			}
		}
		start += end + 1
	}
	return 0, nil, false
}

// result is what a command inside wrote: the failure of the program that reaches
// into the environment, and of starting the command there, are errors, as they
// are on the machine of the application.
func (r *remoteRunner) result(executable string, output core.ProcessOutput) (core.ProcessOutput, error) {
	_, rest, found := cutMarker([]byte(output.Stderr))
	if !found {
		if r.transport.failure != nil {
			if err := r.transport.failure(output, false); err != nil {
				return core.ProcessOutput{}, err
			}
		}
		message := strings.TrimSpace(output.Stderr)
		if message == "" {
			message = strings.TrimSpace(output.Stdout)
		}
		if message == "" {
			message = r.transport.program + " exited with code " + strconv.Itoa(output.ExitCode)
		}
		return core.ProcessOutput{}, &UnreachableError{Message: message}
	}
	output.Stderr = string(rest)
	if r.transport.framed {
		if rest, found := cutOutput([]byte(output.Stdout)); found {
			output.Stdout = string(rest)
		}
	}
	if r.transport.failure != nil {
		if err := r.transport.failure(output, true); err != nil {
			return core.ProcessOutput{}, err
		}
	}
	// The shell says so with these codes that it could not run the command; vfox
	// exits with neither.
	if output.ExitCode == 126 || output.ExitCode == 127 {
		message := strings.TrimSpace(output.Stderr)
		if message == "" {
			message = executable + " cannot be run"
		}
		return core.ProcessOutput{}, &core.ProcessStartError{Executable: executable, Err: errors.New(message)}
	}
	return output, nil
}

// Run implements core.ProcessRunner. A command with a Context in its options ends
// when that is done, as with runContext.
func (r *remoteRunner) Run(executable string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	if options.Context != nil {
		return r.runContext(options.Context, executable, args, options)
	}
	if err := r.transport.allowed(context.Background()); err != nil {
		return core.ProcessOutput{}, err
	}
	leave, err := r.transport.enter(context.Background())
	if err != nil {
		return core.ProcessOutput{}, err
	}
	defer leave()
	arguments, input := r.command(executable, args, options)
	output, err := r.transport.runner.Run(r.transport.program, arguments, r.transport.options(input))
	if err != nil {
		return core.ProcessOutput{}, err
	}
	return r.result(executable, output)
}

// runContext is Run, which ends the command when ctx is done.
func (r *remoteRunner) runContext(ctx context.Context, executable string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	return r.runAtMost(ctx, executable, args, options, 0)
}

// runAtMost is runContext for a command whose standard output is read up to limit
// bytes, where limit is more than 0: one that writes more is ended, and fails with
// errTooMuchOutput.
func (r *remoteRunner) runAtMost(ctx context.Context, executable string, args []string, options core.ProcessOptions, limit int) (core.ProcessOutput, error) {
	if err := r.transport.allowed(ctx); err != nil {
		return core.ProcessOutput{}, err
	}
	leave, err := r.transport.enter(ctx)
	if err != nil {
		return core.ProcessOutput{}, err
	}
	defer leave()
	arguments, input := r.command(executable, args, options)
	output, err := collectAtMost(ctx, r.transport.runner, r.transport.program, arguments, r.transport.options(input), limit)
	if err != nil {
		return core.ProcessOutput{}, err
	}
	return r.result(executable, core.ProcessOutput{
		ExitCode: output.code,
		Stdout:   strings.ToValidUTF8(string(output.stdout), "\uFFFD"),
		Stderr:   strings.ToValidUTF8(string(output.stderr), "\uFFFD"),
	})
}

// Start implements core.ProcessRunner. The output of the command is what follows
// the line of the wrapper on standard error, and all of standard output. With
// options.DataLock, what the wrapper says of the locks is not output: a folder
// that it did not lock goes to a core.UnlockedListener, and the process is a
// core.LockingProcess.
func (r *remoteRunner) Start(executable string, args []string, options core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	if err := r.transport.allowed(context.Background()); err != nil {
		return nil, err
	}
	arguments, input := r.command(executable, args, options)
	grace := r.grace
	if grace <= 0 {
		grace = killGrace
	}
	// A command that runs for long, such as an installation, holds its slot only
	// until it has connected.
	leave, err := r.transport.enter(context.Background())
	if err != nil {
		return nil, err
	}
	process := &remoteProcess{transport: r.transport, listener: listener, grace: grace, leave: leave, locking: options.DataLock}
	running, err := r.transport.runner.Start(r.transport.program, arguments, r.transport.options(input), process)
	if err != nil {
		leave()
		return nil, err
	}
	process.mu.Lock()
	process.running = running
	process.mu.Unlock()
	return process, nil
}

var _ core.LockingProcess = (*remoteProcess)(nil)

// maxPreamble is the most of the standard error that a remoteProcess keeps while
// it waits for the line of the wrapper.
const maxPreamble = 64 << 10

// remoteProcess is a command that runs in an environment.
type remoteProcess struct {
	transport transport
	listener  core.ProcessListener
	grace     time.Duration

	mu      sync.Mutex
	running core.RunningProcess
	// process is the process inside, once the wrapper said which it is.
	process int
	// connected reports that the line of the wrapper came, or that too much came
	// before it for it to come.
	connected bool
	// locking reports that the wrapper takes the locks of the data directories
	// before the command (see holder), and locked that it said that it holds
	// them, after which the command runs.
	locking, locked bool
	// preamble is the standard error before the line of the wrapper, and then,
	// while the wrapper takes the locks, what of its lines has not come whole.
	preamble []byte
	// forward reports that the standard error goes to the listener as it comes.
	forward bool
	// pending is the standard output of a framed transport before outputMarker,
	// and output reports that the standard output goes to the listener as it
	// comes.
	pending []byte
	output  bool
	// leave frees the slot of the transport that the command holds.
	leave  func()
	killed bool
	timer  *time.Timer
	done   bool
	// ended is closed once the command that was asked to end, and what it
	// started, have ended inside the environment; nil before it was asked there.
	ended chan struct{}
}

// Stdout implements core.ProcessListener, for the program.
func (p *remoteProcess) Stdout(chunk []byte) {
	if !p.transport.framed {
		p.listener.Stdout(chunk)
		return
	}
	p.mu.Lock()
	if !p.output {
		p.pending = append(p.pending, chunk...)
		rest, found := cutOutput(p.pending)
		switch {
		case found:
			chunk = rest
		case len(p.pending) > maxPreamble:
			chunk = p.pending
		default:
			p.mu.Unlock()
			return
		}
		p.output, p.pending = true, nil
	}
	p.mu.Unlock()
	if len(chunk) > 0 {
		p.listener.Stdout(chunk)
	}
}

// Stderr implements core.ProcessListener, for the program.
func (p *remoteProcess) Stderr(chunk []byte) {
	p.mu.Lock()
	if p.forward {
		p.mu.Unlock()
		p.listener.Stderr(chunk)
		return
	}
	p.preamble = append(p.preamble, chunk...)
	connected := false
	var ended chan struct{}
	if !p.connected {
		process, rest, found := cutMarker(p.preamble)
		switch {
		case found:
			p.process, p.preamble = process, rest
		case len(p.preamble) > maxPreamble:
			// Without the line of the wrapper, nothing of it follows.
			p.locking = false
		default:
			p.mu.Unlock()
			return
		}
		p.connected, connected = true, true
		if p.killed && p.process > 0 {
			ended = make(chan struct{})
			p.ended = ended
		}
	}
	// What the wrapper says of the locks comes before the output of the command;
	// any other line of it, such as a directory that it cannot change into, is
	// output, as without the locks.
	var unlocked []string
	var said []byte
	if p.locking && !p.locked {
		unlocked, said, p.preamble, p.locked = cutLocks(p.preamble)
		if !p.locked && len(p.preamble) > maxPreamble {
			p.locked = true
		}
	}
	var rest []byte
	if !p.locking || p.locked {
		p.forward, rest, p.preamble = true, p.preamble, nil
	}
	process := p.process
	p.mu.Unlock()
	if connected {
		// The command is connected.
		if p.transport.holds == nil || !p.transport.holds() {
			p.leave()
		}
		if ended != nil {
			p.end(process, ended)
		}
	}
	if listener, ok := p.listener.(core.UnlockedListener); ok {
		for _, directory := range unlocked {
			listener.Unlocked(directory)
		}
	}
	if len(said) > 0 {
		p.listener.Stderr(said)
	}
	if len(rest) > 0 {
		p.listener.Stderr(rest)
	}
}

// cutLocks takes the whole lines that the wrapper writes as it takes the locks of
// the data directories (see holder) from the start of stderr: the folders that it
// did not lock, the other lines, what is left, and whether it said that it holds
// the locks, after which the rest is the output of the command.
func cutLocks(stderr []byte) (unlocked []string, other, rest []byte, locked bool) {
	for {
		end := bytes.IndexByte(stderr, '\n')
		if end < 0 {
			return unlocked, other, stderr, false
		}
		line := strings.TrimRight(string(stderr[:end]), "\r")
		next := stderr[end+1:]
		switch {
		case line == lockedLine:
			return unlocked, other, next, true
		case strings.HasPrefix(line, unlockedPrefix):
			unlocked = append(unlocked, strings.TrimPrefix(line, unlockedPrefix))
		default:
			other = append(other, stderr[:end+1]...)
		}
		stderr = next
	}
}

// Started implements core.LockingProcess: the command of a process that takes no
// locks starts with it.
func (p *remoteProcess) Started() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.locking || p.locked
}

// Wait implements core.RunningProcess. A command that was asked to end has ended
// once what it started has, too: the next one must not run beside it.
func (p *remoteProcess) Wait() int {
	p.mu.Lock()
	running := p.running
	p.mu.Unlock()
	code := running.Wait()
	p.leave()
	p.mu.Lock()
	p.done = true
	if p.timer != nil {
		p.timer.Stop()
	}
	ended := p.ended
	// Without the line of the wrapper, what the program said is the reason.
	preamble, pending := p.preamble, p.pending
	p.preamble, p.forward, p.pending, p.output = nil, true, nil, true
	p.mu.Unlock()
	if len(pending) > 0 {
		p.listener.Stdout(pending)
	}
	if len(preamble) > 0 {
		p.listener.Stderr(preamble)
	}
	if ended != nil {
		select {
		case <-ended:
		case <-time.After(p.grace):
			// Such as where the environment cannot be reached any more.
		}
	}
	return code
}

// Kill implements core.RunningProcess: the command and what it started are asked
// to end with SIGTERM inside the environment, and killed there later (see ender),
// since neither wsl.exe nor docker passes signals on
// (https://github.com/moby/moby/issues/9098); the program that reaches into the
// environment is ended too when the command takes longer than the grace. A
// command whose process the wrapper has not named yet is asked once it has.
func (p *remoteProcess) Kill() {
	p.mu.Lock()
	if p.killed || p.done {
		p.mu.Unlock()
		return
	}
	p.killed = true
	p.timer = time.AfterFunc(p.grace, p.running.Kill)
	process := p.process
	var ended chan struct{}
	if process > 0 {
		ended = make(chan struct{})
		p.ended = ended
	}
	p.mu.Unlock()
	if ended != nil {
		p.end(process, ended)
	}
}

// end ends process, and what it started, inside the environment (see ender), and
// closes ended once that is done. The program that does goes on when the
// application quits at once.
func (p *remoteProcess) end(process int, ended chan<- struct{}) {
	tenths := int(p.grace / 2 / (100 * time.Millisecond))
	running, err := p.transport.runner.Start(p.transport.program,
		p.transport.arguments("sh", "-c", ender, wrapperName, strconv.Itoa(process), strconv.Itoa(tenths)),
		p.transport.options(nil), discard{})
	if err != nil {
		close(ended)
		return
	}
	go func() {
		running.Wait()
		close(ended)
	}()
}

// discard drops the output of a process.
type discard struct{}

func (discard) Stdout([]byte) {}
func (discard) Stderr([]byte) {}

// collected is what a process wrote, as it wrote it, and how it exited.
type collected struct {
	stdout, stderr []byte
	code           int
}

// buffers collects the output of a process: all of it, or, where limit is more
// than 0, its standard output up to limit bytes. The first byte past them closes
// full, and what was kept is dropped.
type buffers struct {
	mu             sync.Mutex
	stdout, stderr bytes.Buffer
	limit          int
	full           chan struct{}
	over           bool
}

func (b *buffers) Stdout(chunk []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.over {
		return
	}
	if b.limit > 0 && b.stdout.Len()+len(chunk) > b.limit {
		b.over = true
		b.stdout = bytes.Buffer{}
		close(b.full)
		return
	}
	b.stdout.Write(chunk)
}

func (b *buffers) Stderr(chunk []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stderr.Write(chunk)
}

// errTooMuchOutput is the failure of a command that wrote more than its caller
// reads.
var errTooMuchOutput = errors.New("the command wrote more than is read of it")

// collect runs executable to its end, or ends it when ctx is done, and returns
// what it wrote.
func collect(ctx context.Context, runner core.ProcessRunner, executable string, args []string, options core.ProcessOptions) (collected, error) {
	return collectAtMost(ctx, runner, executable, args, options, 0)
}

// collectAtMost is collect for a command whose standard output is read up to limit
// bytes, where limit is more than 0: one that writes more is ended at the first
// byte past them, which is not kept, and fails with errTooMuchOutput.
func collectAtMost(ctx context.Context, runner core.ProcessRunner, executable string, args []string, options core.ProcessOptions, limit int) (collected, error) {
	if err := ctx.Err(); err != nil {
		return collected{}, err
	}
	output := buffers{limit: limit, full: make(chan struct{})}
	process, err := runner.Start(executable, args, options, &output)
	if err != nil {
		return collected{}, err
	}
	exit := make(chan int, 1)
	go func() { exit <- process.Wait() }()
	select {
	case code := <-exit:
		output.mu.Lock()
		defer output.mu.Unlock()
		if output.over {
			return collected{}, errTooMuchOutput
		}
		return collected{stdout: output.stdout.Bytes(), stderr: output.stderr.Bytes(), code: code}, nil
	case <-output.full:
		process.Kill()
		return collected{}, errTooMuchOutput
	case <-ctx.Done():
		process.Kill()
		return collected{}, ctx.Err()
	}
}
