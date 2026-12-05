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

package docscheck

import (
	"slices"
	"sort"
	"strings"
	"testing"
)

// TestAnchorsAreThoseOfGitHub holds the anchors of headings to those that GitHub gives them, as its API renders the
// documents of this repository and the cases of GitHub's own rules.
func TestAnchorsAreThoseOfGitHub(t *testing.T) {
	for heading, want := range map[string]string{
		"# Install vfox-plus":                                       "install-vfox-plus",
		"## Windows 11":                                             "windows-11",
		"### `vfxtool sandbox` and more":                            "vfxtool-sandbox-and-more",
		"## The `*.msix` files, and `__init__`":                     "the-msix-files-and-__init__",
		"## [Packaging](#packaging) on _Linux_ and snake_case_name": "packaging-on-linux-and-snake_case_name",
		"## **Bold** and __strong__ text":                           "bold-and-strong-text",
		"## A - B":                                                  "a---b",
		"## What's new?":                                            "whats-new",
		"## vfox.toml & more ##":                                    "vfoxtoml--more",
		"## C# and F#":                                              "c-and-f",
		"## Version 1.0 — release":                                  "version-10--release",
		"## <sup>1</sup> A note ![badge](x.svg) end":                "1-a-note--end",
		"## A &amp; B \\<generic\\>":                                "a--b-generic",
		"## 安装 vfox（可选）":                                            "安装-vfox可选",
		"## 找不到 vfox 时":                                             "找不到-vfox-时",
		"## Pull Request 中的内存":                                      "pull-request-中的内存",
		"> ## Quoted":                                               "quoted",
		"Setext heading\n---":                                       "setext-heading",
		"## ":                                                       "",
	} {
		got := keys(parseDocument(heading + "\n").anchors)
		if !slices.Equal(got, []string{want}) {
			t.Errorf("the anchors of %q = %q, want %q", heading, got, want)
		}
	}
	t.Run("headings of the same anchor are numbered", func(t *testing.T) {
		doc := parseDocument("# A\n## A\n## A-1\n## A\n")
		if got, want := keys(doc.anchors), []string{"a", "a-1", "a-1-1", "a-2"}; !slices.Equal(got, want) {
			t.Errorf("anchors = %q, want %q", got, want)
		}
	})
	t.Run("what is no heading has none", func(t *testing.T) {
		doc := parseDocument("```sh\n# a comment\n```\n\n    x\n\n<!--\n## Hidden\n-->\n\n| a |\n|---|\n\n- item\n---\n")
		if len(doc.anchors) != 0 {
			t.Errorf("anchors = %q", keys(doc.anchors))
		}
	})
	t.Run("HTML names an anchor", func(t *testing.T) {
		doc := parseDocument(`<a name="top"></a> and <span id="custom">x</span> and ` + "`<a id=\"code\">`" + "\n")
		if got, want := keys(doc.anchors), []string{"custom", "top"}; !slices.Equal(got, want) {
			t.Errorf("anchors = %q, want %q", got, want)
		}
	})
}

func keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func TestTheLinksOfADocument(t *testing.T) {
	doc := parseDocument(strings.Join([]string{
		"[a](a.md) ![b](<b c.png>) [![logo](logo.svg)](home.md#x \"title\")",
		"A link in `[code](no.md)` and ``a [span` ](no.md)``.",
		"~~~",
		"[fenced](no.md)",
		"~~~",
		"<!-- [hidden](no.md) -->",
		"[ref]: ../ref.md#r",
		"[^note]: a footnote",
		`<img src="shared/logo.svg" alt="x"> <a href='no'>x</a> <a href="there.md">y</a>`,
		"[wiki](https://en.wikipedia.org/wiki/A_(b)) and [p](dir/(x).md)",
		"A span over two lines: `x",
		"y [no](no.md)` end [yes](yes.md)",
	}, "\n"))
	var got []string
	for _, l := range doc.links {
		got = append(got, l.target)
	}
	want := []string{"a.md", "b c.png", "logo.svg", "home.md#x", "../ref.md#r", "shared/logo.svg", "there.md",
		"https://en.wikipedia.org/wiki/A_(b)", "dir/(x).md", "yes.md"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("links = %q\nwant %q", got, want)
	}
	for _, l := range doc.links {
		if l.target == "yes.md" && l.line != 12 {
			t.Errorf("yes.md is on line %d", l.line)
		}
	}
}

func TestRunFindsTheLinksThatGoNowhere(t *testing.T) {
	repository := func(t *testing.T, english string) string {
		t.Helper()
		root := t.TempDir()
		write(t, root, "README.md", "# R\n\n[简体中文](README.zh-CN.md)\n")
		write(t, root, "README.zh-CN.md", "# R\n\n[English](README.md)\n")
		write(t, root, "docs/en/dev/a.md", "[简体中文](../../zh-CN/dev/a.md)\n\n"+english+"\n")
		write(t, root, "docs/zh-CN/dev/a.md", "# 安装\n\n[English](../../en/dev/a.md)\n")
		write(t, root, "docs/en/dev/b.md", "[简体中文](../../zh-CN/dev/b.md)\n\n## A section\n")
		write(t, root, "docs/zh-CN/dev/b.md", "[English](../../en/dev/b.md)\n\n## 一节\n")
		write(t, root, "shared/tool.go", "package tool\n")
		write(t, root, "shared/README.md", "# Shared\n\n[简体中文](README.zh-CN.md)\n")
		write(t, root, "shared/README.zh-CN.md", "# 共享\n\n[English](README.md)\n")
		write(t, root, "AGENTS.md", "[docs](docs/en/dev/b.md)\n")
		return root
	}
	t.Run("links that go somewhere", func(t *testing.T) {
		root := repository(t, strings.Join([]string{
			"# Here",
			"[file](b.md) [anchor](b.md#a-section) [self](#here) [Chinese](../../zh-CN/dev/a.md#安装)",
			"[encoded](../../zh-CN/dev/b.md#%E4%B8%80%E8%8A%82) [root](/README.md#r) [dir](../../../shared/)",
			"[readme of a directory](../../../shared#shared) [source](../../../shared/tool.go#L1-L3)",
			"[plain](b.md?plain=1#L3) [web](https://example.org/x.md#y) [mail](mailto:a@example.org) [net](//example.org)",
			"[releases](../../../../../releases)",
		}, "\n"))
		if err := Run([]string{"--root", root}); err != nil {
			t.Fatal(err)
		}
	})
	for name, c := range map[string]struct{ link, want string }{
		"a file that is not there":       {"[x](gone.md)", `docs/en/dev/a.md:3 links to "gone.md", which is not there`},
		"a directory that is not there":  {"[x](../../gone/)", "which is not there"},
		"a path of another case":         {"[x](B.md)", "which is not there"},
		"an anchor that is not there":    {"[x](b.md#nothing)", `links to "b.md#nothing", but docs/en/dev/b.md has no anchor #nothing`},
		"an anchor of the document":      {"[x](#nothing)", "has no anchor #nothing"},
		"an anchor of the other case":    {"[x](b.md#A-section)", "has no anchor #A-section"},
		"an anchor of the Chinese page":  {"[x](../../zh-CN/dev/b.md#a-section)", "has no anchor #a-section"},
		"an anchor of a directory":       {"[x](../../../shared#nothing)", "has no anchor #nothing"},
		"a directory without a README":   {"[x](../../en#a)", "directory without a README.md"},
		"an image":                       {"![x](missing.png)", `"missing.png"`},
		"HTML":                           {`<img src="missing.svg">`, `"missing.svg"`},
		"a line of a page, not of plain": {"[x](b.md#L3)", "has no anchor #L3"},
	} {
		t.Run(name, func(t *testing.T) {
			root := repository(t, c.link)
			err := Run([]string{"--root", root})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
	t.Run("in a document without a counterpart", func(t *testing.T) {
		root := repository(t, "x")
		write(t, root, "AGENTS.md", "[x](nowhere.md)\n")
		if err := Run([]string{"--root", root}); err == nil || !strings.Contains(err.Error(), "AGENTS.md:1") {
			t.Fatalf("err = %v", err)
		}
	})
}
