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
		`<img src="shared/logo.svg" alt="x"> <a href='single.md'>x</a> <a href="there.md">y</a> <img src=bare.png alt=x>`,
		"[wiki](https://en.wikipedia.org/wiki/A_(b)) and [p](dir/(x).md)",
		"A span over two lines: `x",
		"y [no](no.md)` end [yes](yes.md)",
	}, "\n"))
	var got []string
	for _, l := range doc.links {
		got = append(got, l.target)
	}
	want := []string{"a.md", "b c.png", "logo.svg", "home.md#x", "../ref.md#r", "shared/logo.svg", "single.md", "there.md", "bare.png",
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
			"[releases](../../../../../releases) [latest](../../../../../releases/latest) [issue](../../../../../issues/123#x)",
			"<a href='b.md#a-section'>single</a> <img src=../../../shared/tool.go> <A HREF=\"b.md\">upper</A> <a\n  href=b.md>two lines</a>",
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
		// The cases of the audit of b0a52d9, which passed.
		"a path above the repository":              {"[x](../../../../docs/en/dev/b.md)", `links to "../../../../docs/en/dev/b.md", which is outside the repository`},
		"a path above the repository to nothing":   {"[y](../../../../shared/gone.md#anchor)", `links to "../../../../shared/gone.md#anchor", which is outside the repository`},
		"a single-quoted attribute":                {`<a href='gone-single.md'>s</a>`, `links to "gone-single.md", which is not there`},
		"a bare attribute":                         {`<img src=gone.png>`, `links to "gone.png", which is not there`},
		"an attribute in capitals":                 {`<IMG SRC="gone-upper.png">`, `links to "gone-upper.png", which is not there`},
		"an attribute on the next line of the tag": {"<a\n  href='gone-lines.md'>x</a>", `links to "gone-lines.md", which is not there`},
		"a single-quoted attribute above the root": {`<a href='../../../../x.md'>s</a>`, `which is outside the repository`},
		"a page of GitHub that is not in the list": {"[x](../../../../../actions)", `links to "../../../../../actions", which is outside the repository`},
		"a path that leaves the page of GitHub":    {"[x](../../../../../releases/../../x)", "which is outside the repository"},
		"too few levels for a page of GitHub":      {"[x](../../../../releases)", `links to "../../../../releases", which is outside the repository`},
		"an absolute path above the repository":    {"[x](/../../releases)", `links to "/../../releases", which is outside the repository`},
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

// The README of the root links GitHub's pages of the repository with ../../releases, and anything else above the root of
// the repository is a link that is wrong, with the file there or not.
func TestLinksAboveTheRootOfTheRepository(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.zh-CN.md", "# R\n\n[English](README.md)\n")
	write(t, root, "docs/en/a.md", "# A\n\n[简体中文](../zh-CN/a.md)\n")
	write(t, root, "docs/zh-CN/a.md", "# A\n\n[English](../en/a.md)\n")
	for name, c := range map[string]struct{ link, want string }{
		"releases":   {"[x](../../releases)", ""},
		"issues":     {"[x](../../issues) <a href='../../issues/new'>new</a>", ""},
		"the parent": {"[x](../docs/en/a.md)", `README.md:3 links to "../docs/en/a.md", which is outside the repository`},
		"a sibling":  {"[x](../../x/y.md)", `links to "../../x/y.md", which is outside the repository`},
		"one level":  {"[x](../releases)", `links to "../releases", which is outside the repository`},
	} {
		t.Run(name, func(t *testing.T) {
			write(t, root, "README.md", "[简体中文](README.zh-CN.md)\n\n"+c.link+"\n")
			err := Run([]string{"--root", root})
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("err = %v, want none", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestTheAttributesOfHTMLTags(t *testing.T) {
	type attribute struct {
		name, value string
		line        int
	}
	for name, c := range map[string]struct {
		text string
		want []attribute
	}{
		"double quotes":                 {`<a href="a.md">`, []attribute{{"href", "a.md", 1}}},
		"single quotes":                 {`<a href='a.md'>`, []attribute{{"href", "a.md", 1}}},
		"no quotes":                     {`<img src=a.png alt=x>`, []attribute{{"src", "a.png", 1}, {"alt", "x", 1}}},
		"spaces around the =":           {"<a href =  'a.md'>", []attribute{{"href", "a.md", 1}}},
		"capitals":                      {`<A HREF="a.md" Id=x>`, []attribute{{"href", "a.md", 1}, {"id", "x", 1}}},
		"another attribute":             {`<a title="see href='x.md'" href="y.md">`, []attribute{{"title", "see href='x.md'", 1}, {"href", "y.md", 1}}},
		"a > in a value":                {`<a title="a>b" href=c.md>`, []attribute{{"title", "a>b", 1}, {"href", "c.md", 1}}},
		"a tag on two lines":            {"x\n<a\n  href='a.md'\n  name=top>\n", []attribute{{"href", "a.md", 3}, {"name", "top", 4}}},
		"a value on two lines":          {"<a title='a\nb' href=c.md>", []attribute{{"title", "a\nb", 1}, {"href", "c.md", 2}}},
		"a self-closing tag":            {`<img src="a.png"/><br/>`, []attribute{{"src", "a.png", 1}}},
		"an attribute and a <":          {`<a href="a.md" <b>`, []attribute{{"href", "a.md", 1}}},
		"a tag that is not":             {"if a <b and c, href=x.md is no link", nil},
		"an address":                    {"<https://example.org/src=x.md> and <mailto:a@example.org>", nil},
		"an attribute with none":        {`<a download href="a.md">`, []attribute{{"href", "a.md", 1}}},
		"an empty value":                {`<a href="">`, []attribute{{"href", "", 1}}},
		"no value at the end":           {`<a href=`, nil},
		"an open quote":                 {`<a href="a.md`, nil},
		"a = for a name":                {`<a =x href="a.md">`, []attribute{{"href", "a.md", 1}}},
		"closing tags":                  {`</a href="a.md">`, nil},
		"a blank line ends a tag":       {"<a\n\nhref='a.md'>", nil},
		"a blank line in a value":       {"<a title='x\n\ny' href=a.md>", nil},
		"a blank line before the value": {"<a href=\n\n'a.md'>", nil},
		"a tag that no > closes":        {"<a href='a.md' title=x", nil},
		"an open quote hides nothing":   {"<a title=\"x>\n<img src=b.png>", []attribute{{"src", "b.png", 2}}},
		"a blank line hides nothing":    {"a <b and\n\n<img src=b.png>", []attribute{{"src", "b.png", 3}}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []attribute
			for _, a := range htmlAttributes(c.text) {
				got = append(got, attribute{a.name, a.value, a.line})
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("htmlAttributes(%q) = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

// HTML names an anchor in any of the three ways, and so does it a link.
func TestHTMLAnchorsAndLinksOfAnyQuoting(t *testing.T) {
	doc := parseDocument("<a name=top></a> <span id='single'>x</span> <b ID=\"upper\">y</b>\n\n[a](#top) [b](#single) [c](#upper)\n")
	if got, want := keys(doc.anchors), []string{"single", "top", "upper"}; !slices.Equal(got, want) {
		t.Errorf("anchors = %q, want %q", got, want)
	}
}
