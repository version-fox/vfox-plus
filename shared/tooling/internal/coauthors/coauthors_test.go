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

package coauthors

import (
	"os/exec"
	"strings"
	"testing"
)

func TestPeopleAreNotTakenForTools(t *testing.T) {
	// The names and addresses of people that hold the name of a tool.
	for _, line := range []string{
		"Co-authored-by: Claude Martin <claude.martin@example.org>",
		"Co-authored-by: Claude <claude@example.org>",
		"Co-authored-by: Claude Opus <opus@example.org>",
		"Co-authored-by: Devin Smith <devin@example.com>",
		"Co-authored-by: Devin <devin@example.com>",
		"Co-authored-by: Gemini Chen <gemini.chen@example.com>",
		"Co-authored-by: Ray <ray@raider.example.org>",
		"Co-authored-by: Aïda Aider <aida@example.com>",
		"Co-authored-by: Cursor Fan <fan@codex.example.com>",
		"Co-authored-by: An Opencode Contributor <opencode.fan@example.com>",
		"Co-authored-by: Mallory <12345+claude-fan@users.noreply.github.com>",
		"Co-authored-by: Anthropic Employee <someone@anthropic.com>",
		"Co-Authored-By: Jane Doe <12345+janedoe@users.noreply.github.com>",
		"Signed-off-by: Claude <noreply@anthropic.com>",
		"  Co-authored-by: opencode <noreply@opencode.ai>",
		"The check refuses a trailer such as Co-authored-by: opencode <noreply@opencode.ai>.",
	} {
		if found := Find("Change the code\n\n" + line + "\n"); found != nil {
			t.Errorf("%q is taken for a tool", line)
		}
	}
}

func TestTheTrailersOfTheToolsAreFound(t *testing.T) {
	// As the tools write them.
	for _, line := range []string{
		"Co-Authored-By: Claude <noreply@anthropic.com>",
		"Co-Authored-By: Claude Opus 4.5 (1M context) <noreply@anthropic.com>",
		"Co-authored-by: Claude Sonnet 4.6 <claude@example.com>",
		"Co-authored-by: Claude Code <someone@example.com>",
		"Co-authored-by: claude[bot] <209825114+claude[bot]@users.noreply.github.com>",
		"Co-authored-by: Claude <81847+claude@users.noreply.github.com>",
		"Co-authored-by: Codex <noreply@openai.com>",
		"Co-authored-by: GPT 5.4 <codex@openai.com>",
		"Co-authored-by: codex <267193182+codex@users.noreply.github.com>",
		"Co-authored-by: chatgpt-codex-connector[bot] <199175422+chatgpt-codex-connector[bot]@users.noreply.github.com>",
		"Co-Authored-By: opencode <noreply@opencode.ai>",
		"Co-Authored-By: opencode noreply@opencode.ai",
		"co-authored-by: OpenCode",
		"Co-authored-by: opencode-agent[bot] <opencode-agent[bot]@users.noreply.github.com>",
		"Co-authored-by: Copilot <175728472+Copilot@users.noreply.github.com>",
		"Co-authored-by: Copilot App <223556219+Copilot@users.noreply.github.com>",
		"Co-authored-by: Copilot Autofix powered by AI <175728472+Copilot@users.noreply.github.com>",
		"Co-authored-by: copilot-swe-agent[bot] <198982749+Copilot@users.noreply.github.com>",
		"Co-authored-by: GitHub Copilot <copilot@github.com>",
		"Co-authored-by: Cursor <cursoragent@cursor.com>",
		"Co-authored-by: Cursor Agent <199161495+cursoragent@users.noreply.github.com>",
		"Co-authored-by: devin-ai-integration[bot] <158243242+devin-ai-integration[bot]@users.noreply.github.com>",
		"Co-Authored-By: Devin <158243242+devin-ai-integration[bot]@users.noreply.github.com>",
		"Co-authored-by: aider (gpt-4o) <noreply@aider.chat>",
		"Co-authored-by: aider (claude-sonnet-4-5) <aider@example.com>",
		"Co-authored-by: gemini-code-assist[bot] <176961590+gemini-code-assist[bot]@users.noreply.github.com>",
		"Co-authored-by: Gemini <gemini-code-assist@google.com>",
		"Co-authored-by: Gemini CLI <gemini@example.com>",
		"Co-authored-by: google-labs-jules[bot] <161369871+google-labs-jules[bot]@users.noreply.github.com>",
		"CO-AUTHORED-BY :  opencode   <noreply@OpenCode.ai>  \r",
	} {
		if found := Find("Change the code\r\n\r\n" + line + "\n"); len(found) != 1 || found[0] != strings.TrimRight(line, "\r") {
			t.Errorf("Find(%q) = %q", line, found)
		}
	}
}

func TestRun(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "Start")
	git("tag", "start")
	git("commit", "-q", "--allow-empty", "-m", "Change the code\n\nCo-authored-by: Claude Martin <claude@example.org>")
	if err := Run([]string{"--root", root, "start..HEAD"}); err != nil {
		t.Fatalf("a person was refused: %v", err)
	}
	git("commit", "-q", "--allow-empty", "-m", "Change it again\n\nCo-authored-by: opencode <noreply@opencode.ai>")
	git("commit", "-q", "--allow-empty", "-m", "And again")
	if err := Run([]string{"--root", root, "start..HEAD"}); err == nil || !strings.Contains(err.Error(), "co-author") {
		t.Fatalf("the trailer of a tool passed: %v", err)
	}
	// Only the commits of the range.
	if err := Run([]string{"--root", root, "HEAD~1..HEAD"}); err != nil {
		t.Fatalf("a commit outside the range was read: %v", err)
	}
	for name, args := range map[string][]string{
		"no range":            {"--root", root},
		"two ranges":          {"--root", root, "a..b", "c..d"},
		"an option":           {"--root", root, "--", "--all"},
		"a range not there":   {"--root", root, "nowhere..HEAD"},
		"no repository":       {"--root", t.TempDir(), "HEAD"},
		"an unknown argument": {"--nope"},
	} {
		if err := Run(args); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
