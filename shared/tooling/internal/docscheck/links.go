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
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// document is what the check of the links reads of a Markdown document.
type document struct {
	// links are the destinations of its links, images and HTML attributes.
	links []link
	// anchors are those that GitHub gives it: of its headings, and of the HTML elements that name one.
	anchors map[string]bool
}

// link is the destination of a link, and the line that it is on.
type link struct {
	line   int
	target string
}

var (
	// atxHeading is a heading that starts with #, and closingMarks the # that may close it.
	atxHeading   = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]+(.*))?$`)
	closingMarks = regexp.MustCompile(`(^|[ \t]+)#+[ \t]*$`)
	// setextUnderline turns the line above it into a heading.
	setextUnderline = regexp.MustCompile(`^ {0,3}(?:=+|-+)[ \t]*$`)
	// quoteMarks open the lines of a quotation, whose headings have anchors too.
	quoteMarks = regexp.MustCompile(`^(?: {0,3}> ?)+`)
	// blockStart begins a line that is no paragraph that a setext underline can turn into a heading.
	blockStart = regexp.MustCompile(`^ {0,3}(?:#|>|[-+*] |\d+[.)] |\||<)`)

	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	// reference is the definition of a link by its label; a footnote, [^1]:, is none.
	reference = regexp.MustCompile(`^ {0,3}\[[^\]^][^\]]*\]:[ \t]*(<[^>]*>|\S+)`)
	htmlTag   = regexp.MustCompile(`</?[a-zA-Z][^<>]*>`)

	headingImage     = regexp.MustCompile(`!\[[^\]]*\](?:\([^()]*(?:\([^()]*\))?[^()]*\)|\[[^\]]*\])`)
	headingLink      = regexp.MustCompile(`\[([^\]]*)\](?:\([^()]*(?:\([^()]*\))?[^()]*\)|\[[^\]]*\])`)
	autolink         = regexp.MustCompile(`<((?:https?://|mailto:)[^<>\s]*)>`)
	underscoreMarked = regexp.MustCompile(`(^|[^\p{L}\p{N}_])_{1,2}([^_\s](?:[^_]*[^_\s])?)_{1,2}($|[^\p{L}\p{N}_])`)

	// lineAnchor is a fragment of a file as GitHub shows its source: L12, or L12-L20.
	lineAnchor = regexp.MustCompile(`^L\d+(?:-L\d+)?$`)
	// scheme is the start of a destination that is an address, not a path of the repository.
	scheme = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z0-9+.-]*:|//)`)
)

// parseDocument reads the links and the anchors of a Markdown document. Fenced code, HTML comments and, for the links,
// code spans hold neither.
func parseDocument(content string) document {
	content = htmlComment.ReplaceAllStringFunc(content, func(comment string) string {
		return strings.Repeat("\n", strings.Count(comment, "\n"))
	})
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	// The lines of fenced code are emptied, so that the numbers of the others stay.
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimLeft(quoteMarks.ReplaceAllString(line, ""), " ")
		marker := fenceMarker(trimmed)
		switch {
		case fence == "" && marker != "":
			fence = marker
			lines[i] = ""
		case fence != "":
			if marker != "" && strings.HasPrefix(trimmed, fence) && strings.TrimRight(trimmed, " \t"+fence[:1]) == "" {
				fence = ""
			}
			lines[i] = ""
		}
	}

	doc := document{anchors: map[string]bool{}}
	occurrences := map[string]int{}
	heading := func(text string) {
		base := slug(headingText(text))
		anchor := base
		for {
			if _, used := occurrences[anchor]; !used {
				break
			}
			occurrences[base]++
			anchor = base + "-" + strconv.Itoa(occurrences[base])
		}
		occurrences[anchor] = 0
		doc.anchors[anchor] = true
	}
	for i, line := range lines {
		plain := quoteMarks.ReplaceAllString(line, "")
		if match := atxHeading.FindStringSubmatch(plain); match != nil {
			heading(closingMarks.ReplaceAllString(match[1], ""))
			continue
		}
		if i > 0 && setextUnderline.MatchString(plain) {
			if above := quoteMarks.ReplaceAllString(lines[i-1], ""); strings.TrimSpace(above) != "" && !blockStart.MatchString(above) {
				heading(above)
			}
		}
	}

	text := withoutCodeSpans(strings.Join(lines, "\n"))
	for _, attribute := range htmlAttributes(text) {
		value := html.UnescapeString(attribute.value)
		switch attribute.name {
		case "id", "name":
			if value != "" {
				doc.anchors[value] = true
			}
		case "href", "src":
			doc.links = append(doc.links, link{attribute.line, value})
		}
	}
	for i, line := range strings.Split(text, "\n") {
		number := i + 1
		if match := reference.FindStringSubmatch(line); match != nil {
			doc.links = append(doc.links, link{number, strings.Trim(match[1], "<>")})
		}
		for _, target := range inlineTargets(line) {
			doc.links = append(doc.links, link{number, target})
		}
	}
	return doc
}

// htmlAttribute is an attribute of an HTML start tag: its name in lower case, its value without the quotes,
// and the line that the value starts on.
type htmlAttribute struct {
	name, value string
	line        int
}

// blankLine ends a paragraph, and so a tag: no start tag of a Markdown document spans one.
var blankLine = regexp.MustCompile(`\n[ \t\r]*\n`)

// htmlAttributes reads the attributes of the start tags of a text as an HTML parser does: after the name of the
// tag come the attributes, each a name that may have a value, and a value is "double-quoted", 'single-quoted' or
// bare, which ends at a space or at the ">". A tag may span lines, and the names of the attributes are in any case.
// A "<" and a letter that no ">" closes before the paragraph ends are text, as in "a <b and c, href=x", and so is
// an address, <https://example.org/src=x>, whose name of a tag is not followed by a space or the end of the tag.
func htmlAttributes(text string) []htmlAttribute {
	var found []htmlAttribute
	line, counted := 1, 0
	for i := 0; i+1 < len(text); i++ {
		if text[i] != '<' || !isASCIILetter(text[i+1]) {
			continue
		}
		attributes, end := scanTag(text, i)
		for _, attribute := range attributes {
			line += strings.Count(text[counted:attribute.line], "\n")
			counted = attribute.line
			attribute.line = line
			found = append(found, attribute)
		}
		i = max(i, end-1)
	}
	return found
}

// scanTag reads the start tag at text[start], which is a "<" and a letter. It returns its attributes, with the offset of
// the value in place of the line, and the offset where the tag ends. Where it is no tag it returns no attribute and
// the offset after the "<", so that a tag in what it read is read on its own.
func scanTag(text string, start int) ([]htmlAttribute, int) {
	n := len(text)
	isSpace := func(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }
	// space skips the spaces from i on, and says where they end and whether they hold a blank line.
	space := func(i int) (int, bool) {
		from := i
		for i < n && isSpace(text[i]) {
			i++
		}
		return i, blankLine.MatchString(text[from:i])
	}
	i := start + 1
	for i < n && !isSpace(text[i]) && text[i] != '/' && text[i] != '>' {
		i++
	}
	if i < n && !isSpace(text[i]) && text[i] != '>' && !strings.HasPrefix(text[i:], "/>") {
		return nil, start + 1
	}
	var attributes []htmlAttribute
	for i < n {
		var blank bool
		for i < n && (isSpace(text[i]) || text[i] == '/') {
			if isSpace(text[i]) {
				if i, blank = space(i); blank {
					return nil, start + 1
				}
				continue
			}
			i++
		}
		if i >= n {
			break
		}
		if text[i] == '>' {
			return attributes, i + 1
		}
		nameStart := i
		for i < n && !isSpace(text[i]) && text[i] != '/' && text[i] != '>' && text[i] != '=' {
			i++
		}
		if i == nameStart {
			// A "=" where a name should be.
			i++
			continue
		}
		name := strings.ToLower(text[nameStart:i])
		if i, blank = space(i); blank {
			return nil, start + 1
		}
		if i >= n || text[i] != '=' {
			continue
		}
		if i, blank = space(i + 1); blank {
			return nil, start + 1
		}
		if i >= n {
			break
		}
		var value string
		valueStart := i
		if quote := text[i]; quote == '"' || quote == '\'' {
			closing := strings.IndexByte(text[i+1:], quote)
			if closing < 0 {
				return nil, start + 1
			}
			valueStart = i + 1
			value = text[valueStart : valueStart+closing]
			if blankLine.MatchString(value) {
				return nil, start + 1
			}
			i = valueStart + closing + 1
		} else {
			for i < n && !isSpace(text[i]) && text[i] != '>' {
				i++
			}
			value = text[valueStart:i]
		}
		attributes = append(attributes, htmlAttribute{name: name, value: value, line: valueStart})
	}
	// The tag is not closed.
	return nil, start + 1
}

// isASCIILetter reports whether b starts the name of a tag.
func isASCIILetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// inlineTargets returns the destinations of the inline links and images of a line: what follows "](", up to the ")" that
// closes it or the space before a title, with the parentheses in it in pairs, or what is between "<" and ">".
func inlineTargets(line string) []string {
	var targets []string
	for rest := line; ; {
		at := strings.Index(rest, "](")
		if at < 0 {
			return targets
		}
		rest = rest[at+2:]
		destination := strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(destination, "<") {
			if end := strings.IndexByte(destination, '>'); end > 0 {
				targets = append(targets, destination[1:end])
			}
			continue
		}
		depth, end := 0, len(destination)
	scan:
		for i, r := range destination {
			switch r {
			case ' ', '\t':
				end = i
				break scan
			case '(':
				depth++
			case ')':
				if depth == 0 {
					end = i
					break scan
				}
				depth--
			}
		}
		if destination[:end] != "" {
			targets = append(targets, destination[:end])
		}
	}
}

// withoutCodeSpans replaces each code span with "C", keeping its line breaks. A run of backticks opens a span that the
// next run of the same length closes; one without it is text. A span ends within its paragraph.
func withoutCodeSpans(content string) string {
	var out strings.Builder
	for i, paragraph := range strings.Split(content, "\n\n") {
		if i > 0 {
			out.WriteString("\n\n")
		}
		for {
			open, length := backticks(paragraph, 0)
			if open < 0 {
				break
			}
			end := -1
			for from := open + length; ; {
				at, n := backticks(paragraph, from)
				if at < 0 {
					break
				}
				if n == length {
					end = at + n
					break
				}
				from = at + n
			}
			if end < 0 {
				out.WriteString(paragraph[:open+length])
				paragraph = paragraph[open+length:]
				continue
			}
			out.WriteString(paragraph[:open])
			out.WriteString("C" + strings.Repeat("\n", strings.Count(paragraph[open:end], "\n")))
			paragraph = paragraph[end:]
		}
		out.WriteString(paragraph)
	}
	return out.String()
}

// backticks finds the first run of backticks from from on, and its length; -1 without one.
func backticks(text string, from int) (int, int) {
	at := strings.IndexByte(text[from:], '`')
	if at < 0 {
		return -1, 0
	}
	at += from
	n := 1
	for at+n < len(text) && text[at+n] == '`' {
		n++
	}
	return at, n
}

// headingText is the text of a heading as GitHub renders it: of its code spans what they hold, of its links their text,
// and none of its images, of its HTML or of the marks of emphasis.
func headingText(heading string) string {
	heading, literals := setAsideLiterals(heading)
	heading = headingImage.ReplaceAllString(heading, "")
	heading = headingLink.ReplaceAllString(heading, "$1")
	heading = autolink.ReplaceAllString(heading, "$1")
	heading = htmlTag.ReplaceAllString(heading, "")
	for {
		next := underscoreMarked.ReplaceAllString(heading, "$1$2$3")
		if next == heading {
			break
		}
		heading = next
	}
	heading = html.UnescapeString(heading)
	for i, literal := range literals {
		heading = strings.Replace(heading, "\x00"+strconv.Itoa(i)+"\x00", literal, 1)
	}
	return strings.TrimSpace(heading)
}

// setAsideLiterals replaces what a heading says as it is written, so that none of it is read as a mark: what its code
// spans hold, and the punctuation that a backslash escapes. The i-th literal stands where \x00i\x00 does.
func setAsideLiterals(heading string) (string, []string) {
	var out strings.Builder
	var literals []string
	aside := func(literal string) {
		out.WriteString("\x00" + strconv.Itoa(len(literals)) + "\x00")
		literals = append(literals, literal)
	}
	for i := 0; i < len(heading); {
		switch {
		case heading[i] == '\\' && i+1 < len(heading) && isASCIIPunctuation(heading[i+1]):
			aside(heading[i+1 : i+2])
			i += 2
		case heading[i] == '`':
			open, length := backticks(heading, i)
			end, n := -1, 0
			for from := open + length; ; from = end + n {
				if end, n = backticks(heading, from); end < 0 || n == length {
					break
				}
			}
			if end < 0 {
				out.WriteString(heading[i : i+length])
				i += length
				continue
			}
			code := heading[i+length : end]
			if len(code) > 1 && strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") {
				code = code[1 : len(code)-1]
			}
			aside(code)
			i = end + length
		default:
			out.WriteByte(heading[i])
			i++
		}
	}
	return out.String(), literals
}

// isASCIIPunctuation reports whether a backslash before the byte escapes it.
func isASCIIPunctuation(b byte) bool {
	return b >= '!' && b <= '~' && !(b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z')
}

// slug is the anchor that GitHub gives a heading with the text: in lower case, without what is neither a letter, a
// mark, a number, a connector such as "_", a hyphen or a space, and with a hyphen for each space. A heading of the same
// anchor as one before it gets -1, -2 and so on.
func slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-', r == '‌', r == '‍',
			unicode.IsLetter(r), unicode.IsMark(r), unicode.In(r, unicode.Nd, unicode.Nl, unicode.Pc):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// documents reads the Markdown documents once.
type documents struct {
	root   string
	parsed map[string]document
}

func (d *documents) read(path string) (document, error) {
	if doc, ok := d.parsed[path]; ok {
		return doc, nil
	}
	content, err := os.ReadFile(path) //nolint:gosec // The repository's own docs.
	if err != nil {
		return document{}, err
	}
	if d.parsed == nil {
		d.parsed = map[string]document{}
	}
	d.parsed[path] = parseDocument(string(content))
	return d.parsed[path], nil
}

// brokenLinks returns a line for each link of the document at file that goes to a file or an anchor of the repository
// that is not there. Links to addresses are not followed.
func (d *documents) brokenLinks(file string) ([]string, error) {
	doc, err := d.read(file)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, l := range doc.links {
		reason, err := d.broken(file, l.target)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			problems = append(problems, fmt.Sprintf("%s:%d links to %q, %s", filepath.ToSlash(relPath(d.root, file)), l.line, l.target, reason))
		}
	}
	return problems, nil
}

// githubPages are the pages of the repository on GitHub that a document may link to by a path above the repository:
// GitHub shows a document at /OWNER/REPO/blob/BRANCH/PATH, so ../../releases from the root of the repository is
// /OWNER/REPO/releases, and so is ../../../../../releases from docs/en/dev. Any other path above the repository leads to
// a page that is not there, as ../docs/x.md from README.md, which is /OWNER/REPO/blob/docs/x.md, and a link to
// it is wrong whether or not a file of that name is on the disk.
var githubPages = []string{"releases", "issues"}

// isGitHubPage reports whether outside, the path of a link relative to the root of the repository, is a page of
// the repository on GitHub, or below one.
func isGitHubPage(outside string) bool {
	rest, ok := strings.CutPrefix(filepath.ToSlash(outside), "../../")
	if !ok {
		return false
	}
	first, _, _ := strings.Cut(rest, "/")
	return slices.Contains(githubPages, first)
}

// broken says why the destination of a link of the document at file goes nowhere, or "" when it goes somewhere or is no
// path of the repository: an address, or one of the pages of GitHub of the repository, such as ../../releases.
func (d *documents) broken(file, target string) (string, error) {
	if target == "" || scheme.MatchString(target) {
		return "", nil
	}
	path, fragment, anchored := strings.Cut(target, "#")
	path, query, _ := strings.Cut(path, "?")
	path, err := url.PathUnescape(path)
	if err != nil {
		return "which is not a path", nil
	}
	if fragment, err = url.PathUnescape(fragment); err != nil {
		return "whose anchor is not one", nil
	}
	destination := file
	switch {
	case strings.HasPrefix(path, "/"):
		destination = filepath.Join(d.root, filepath.FromSlash(path))
	case path != "":
		destination = filepath.Join(filepath.Dir(file), filepath.FromSlash(path))
	}
	inside, err := filepath.Rel(d.root, destination)
	if err != nil || inside == ".." || strings.HasPrefix(filepath.ToSlash(inside), "../") {
		// A path that starts at the root of the repository, as /../x, has no page of GitHub above it.
		if err == nil && !strings.HasPrefix(path, "/") && isGitHubPage(inside) {
			return "", nil
		}
		return "which is outside the repository", nil
	}
	info, err := os.Stat(destination)
	if err != nil {
		return "which is not there", nil
	}
	if !anchored {
		return "", nil
	}
	if info.IsDir() {
		// GitHub shows the README of the directory under its list.
		destination = filepath.Join(destination, "README.md")
		if _, err := os.Stat(destination); err != nil {
			return "which is a directory without a README.md for the anchor", nil
		}
	}
	if !strings.EqualFold(filepath.Ext(destination), ".md") || strings.Contains(query, "plain=1") && lineAnchor.MatchString(fragment) {
		return "", nil
	}
	doc, err := d.read(destination)
	if err != nil {
		return "", err
	}
	if !doc.anchors[fragment] {
		return fmt.Sprintf("but %s has no anchor #%s", filepath.ToSlash(relPath(d.root, destination)), fragment), nil
	}
	return "", nil
}
