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

package gateway

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The pages that the gateway serves itself are drawn in the design system of the web interface (docs/en/dev/design-system.md,
// "The pages of the gateway"): its colours, its springs, its type scale, its shapes and its icons, which are the desktop's.
// These tests fail when one of them moves without the other, as those of webapp_design_test.go do for the interface, and
// they say what the pages must be.

var (
	cssComment  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	tokenBlocks = regexp.MustCompile(`(?s):root\s*\{\s*(--m3-[^}]*)\}`)
)

// styleOfThePages is the style of the pages without its comments.
func styleOfThePages() string { return cssComment.ReplaceAllString(pageCSS, "") }

func TestTheColoursOfThePagesAreTheSchemeOfTheSeed(t *testing.T) {
	role := regexp.MustCompile(`--m3-([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})`)
	// The light roles are those of the root, and the dark ones those that the root has when the browser prefers dark.
	lightPart, darkPart, found := strings.Cut(styleOfThePages(), "@media (prefers-color-scheme:dark){")
	if !found {
		t.Fatal("the style has no colours for a browser that prefers the dark theme")
	}
	for theme, part := range map[string]string{"light": lightPart, "dark": darkPart} {
		blocks := tokenBlocks.FindAllStringSubmatch(part, -1)
		if len(blocks) == 0 {
			t.Fatalf("the style has no colours for the %s theme", theme)
		}
		got := map[string]string{}
		for _, m := range role.FindAllStringSubmatch(blocks[0][1], -1) {
			got[m[1]] = m[2]
		}
		sameRoles(t, "the "+theme+" theme of the pages", got, schemeRoles(theme == "dark"))
	}
}

// What the browser draws around the page, its address bar on a phone, is the surface of the page.
func TestTheThemeColourOfThePagesIsTheSurface(t *testing.T) {
	for scheme, dark := range map[string]bool{"light": false, "dark": true} {
		meta := `<meta name="theme-color" content="` + schemeRoles(dark)["surface"] + `" media="(prefers-color-scheme: ` + scheme + `)">`
		if !strings.Contains(pageSource, meta) {
			t.Errorf("the pages lack %s", meta)
		}
	}
}

// The pages colour with the roles of the scheme and with nothing else: no colour of their own is written outside the two blocks
// that hold the roles.
func TestThePagesColourOnlyWithTheRolesOfTheScheme(t *testing.T) {
	rest := tokenBlocks.ReplaceAllString(styleOfThePages(), "")
	for _, literal := range regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(`).FindAllString(rest, -1) {
		t.Errorf("the style has the colour %s of its own: use a role of the scheme", literal)
	}
}

func TestTheSpringsOfThePagesAreTheExpressiveSprings(t *testing.T) {
	names := make([]string, 0, len(pageSprings))
	for name := range pageSprings {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		millis, linear := springCSS(pageSprings[name])
		wantTime, wantCurve := "--sp-"+name+"-t:"+millis+";", "--sp-"+name+":"+linear+";"
		if !strings.Contains(pageCSS, wantTime) || !strings.Contains(pageCSS, wantCurve) {
			t.Errorf("the pages do not have the spring %s of mygo/ui/kit (damping %v, stiffness %v); in :root and in the @supports block of pages.css they must be\n  %s\n  %s",
				name, pageSprings[name].Damping, pageSprings[name].Stiffness, wantTime, wantCurve)
		}
	}
}

func TestThePagesMoveOnTheirSprings(t *testing.T) {
	style := styleOfThePages()
	timed := regexp.MustCompile(`(?:transition|animation):[^;}]*`)
	literalDuration := regexp.MustCompile(`(?:^|[\s,])\d*\.?\d+m?s\b`)
	moving := 0
	for _, declaration := range timed.FindAllString(style, -1) {
		moving++
		if literalDuration.MatchString(declaration) {
			t.Errorf("%q has a duration of its own: use the --sp-* variables of the springs", declaration)
		}
		if strings.Contains(declaration, "cubic-bezier") {
			t.Errorf("%q has a curve of its own: use the --sp-* variables of the springs", declaration)
		}
	}
	if moving == 0 {
		t.Error("nothing of the pages moves")
	}
	for _, line := range strings.Split(style, "\n") {
		if strings.Contains(line, "cubic-bezier(") && !strings.HasPrefix(strings.TrimSpace(line), "--sp-") {
			t.Errorf("a curve of its own outside the fallbacks of the springs: %s", strings.TrimSpace(line))
		}
	}
	// And they stand still for those who ask for it.
	if !strings.Contains(style, "@media (prefers-reduced-motion:reduce)") {
		t.Error("the pages do not stand still when the browser asks for less motion")
	}
}

// The sizes of text are those of the type scale of the design system (11, 12, 14, 16, 22, 24, 28, 32, 36, 45 and 57 px, and the
// 13 px of monospace) in rem, so that the pages follow the font size of the browser.
func TestTheTextOfThePagesIsInTheSizesOfTheTypeScale(t *testing.T) {
	style := styleOfThePages()
	scale := []string{".6875", ".75", ".8125", ".875", "1", "1.375", "1.5", "1.75", "2", "2.25", "2.8125", "3.5625"}
	sizes := regexp.MustCompile(`font-size:([0-9.]+)rem|font:[0-9]+\s+([0-9.]+)rem`).FindAllStringSubmatch(style, -1)
	if len(sizes) == 0 {
		t.Fatal("the pages set no size of text")
	}
	for _, size := range sizes {
		if got := size[1] + size[2]; !slices.Contains(scale, got) {
			t.Errorf("the size %srem is not on the type scale", got)
		}
	}
	if pixels := regexp.MustCompile(`font-size:[0-9.]+px`).FindString(style); pixels != "" {
		t.Errorf("%s: sizes of text are in rem", pixels)
	}
}

// The shapes that the pages stand their icons on are the shapes of the avatars of the web interface, which are those of the
// shape library of the desktop: the clip paths of the sprite are the ones that the library makes, and every shape has a rule.
func TestTheShapesOfThePagesAreTheShapesOfTheAvatars(t *testing.T) {
	rule := regexp.MustCompile(`\.s(\d+)\{clip-path:url\(#av-shape-(\d+)\)\}`)
	rules := rule.FindAllStringSubmatch(styleOfThePages(), -1)
	if len(rules) == 0 {
		t.Fatal("the pages have no shape")
	}
	drawn := map[string]bool{}
	for _, m := range rules {
		if m[1] != m[2] {
			t.Errorf("the rule of .s%s clips to the shape %s", m[1], m[2])
		}
		drawn[m[1]] = true
		index := 0
		for _, digit := range m[1] {
			index = index*10 + int(digit-'0')
		}
		if index >= len(shapes.AvatarShapes) {
			t.Fatalf("the library has no shape %d", index)
		}
		if line := avatarClip(index, shapes.AvatarShapes[index]); !strings.Contains(pageSprite, line) {
			t.Errorf("the sprite of the pages lacks the shape %d:\n%s", index, line)
		}
	}
	for _, m := range regexp.MustCompile(`<clipPath id="av-shape-(\d+)"`).FindAllStringSubmatch(pageSprite, -1) {
		if !drawn[m[1]] {
			t.Errorf("the sprite has the shape %s, which no rule uses", m[1])
		}
	}
	// And the shapes that a page says that it uses are shapes that it has.
	for _, class := range heroClasses() {
		if strings.HasPrefix(class, "s") && !drawn[strings.TrimPrefix(class, "s")] {
			t.Errorf("a page stands on the shape %s, which the style does not draw", class)
		}
	}
}

// heroPages are every page and state that has a hero.
func heroPages() []view {
	return []view{
		{Page: pageIntro}, {Page: pageConnect}, {Page: pageHome, State: stateUnpaired}, {Page: pageHome, State: stateEnded}, {Page: pageHome, State: statePaired},
		{Page: pageTrust}, {Page: pageTrust, Changed: true}, {Page: pageInvite}, {Page: pageForget}, {Page: pageError, Code: "notFound"},
	}
}

// heroClasses are the classes that the shapes of the pages have.
func heroClasses() []string {
	var classes []string
	for _, page := range heroPages() {
		classes = append(classes, strings.Fields(page.Hero().Class)...)
	}
	return classes
}

// The icons of the pages are Material Symbols Rounded, from the set that shared/icons.json pins and `vfxtool prepare` cuts: every
// symbol of the sprite is the one of that set, every icon that a page names is in the sprite, and none is there that nothing
// names.
func TestTheIconsOfThePagesAreThoseOfTheIconSet(t *testing.T) {
	symbol := regexp.MustCompile(`<symbol id="(i-[a-z0-9-]+)" viewBox="([^"]*)"><path d="([^"]*)"/></symbol>`)
	symbols := map[string][2]string{}
	for _, m := range symbol.FindAllStringSubmatch(pageSprite, -1) {
		symbols[m[1]] = [2]string{m[2], m[3]}
	}
	if len(symbols) == 0 {
		t.Fatal("the sprite has no icons")
	}

	named := map[string]bool{}
	for _, text := range []string{pageSource, pageJS} {
		for _, m := range regexp.MustCompile(`#(i-[a-z0-9-]+)`).FindAllStringSubmatch(text, -1) {
			named[m[1]] = true
		}
	}
	for _, page := range heroPages() {
		named[page.Hero().Icon] = true
	}
	for name := range named {
		if _, ok := symbols[name]; !ok {
			t.Errorf("a page names the icon %s, which the sprite lacks", name)
		}
	}
	for name := range symbols {
		if !named[name] {
			t.Errorf("the sprite has the icon %s, which nothing names", name)
		}
	}

	dir := filepath.Join("..", "assets", "icons")
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("the icons of the set are cut by `vfxtool prepare --root mygo`, which has not run here: %v", err)
	}
	for name, got := range symbols {
		file := strings.ReplaceAll(strings.TrimPrefix(name, "i-"), "-", "_") + ".svg"
		content, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // The icons that prepare cut.
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want := regexp.MustCompile(`viewBox="([^"]*)".*<path[^>]* d="([^"]*)"`).FindStringSubmatch(string(content))
		if want == nil || want[1] != got[0] || want[2] != got[1] {
			t.Errorf("the icon %s of the sprite is not the one of %s", name, file)
		}
	}
}

// The web interface inlines the icons that it draws, as the pages of the gateway do: each is a symbol that shared/icons.json
// lists, so that `vfxtool prepare` cuts it and the interfaces name their icons alike, drawn as the set pins it, outlined, or
// filled where its name says so.
func TestTheIconsOfTheWebInterfaceAreThoseOfTheIconSet(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "web", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("..", "assets", "icons")
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("the icons of the set are cut by `vfxtool prepare --root mygo`, which has not run here: %v", err)
	}
	data, err := os.ReadFile(filepath.Join("..", "assets", "icons.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Icons map[string]string `json:"icons"`
	}
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, symbol := range table.Icons {
		listed[symbol] = true
	}

	symbols := regexp.MustCompile(`<symbol id="i-([a-z0-9-]+)" viewBox="([^"]*)"><path d="([^"]*)"/></symbol>`).FindAllStringSubmatch(string(page), -1)
	if len(symbols) == 0 || len(symbols) != strings.Count(string(page), "<symbol ") {
		t.Fatalf("%d of the %d symbols of the sprite are of one path in a box", len(symbols), strings.Count(string(page), "<symbol "))
	}
	for _, m := range symbols {
		name, filled := strings.CutSuffix(m[1], "-fill")
		symbol := strings.ReplaceAll(name, "-", "_")
		if !listed[symbol] {
			t.Errorf("the icon %s of the web interface is not listed in shared/icons.json", m[1])
			continue
		}
		file := symbol + ".svg"
		if filled {
			file = symbol + "-fill.svg"
		}
		content, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // The icons that prepare cut.
		if err != nil {
			t.Errorf("%s: %v", m[1], err)
			continue
		}
		want := regexp.MustCompile(`viewBox="([^"]*)".*<path[^>]* d="([^"]*)"`).FindStringSubmatch(string(content))
		if want == nil || want[1] != m[2] || want[2] != m[3] {
			t.Errorf("the icon %s of the web interface is not the one of %s", m[1], file)
		}
	}
}

// styleRule is a rule of a style sheet: the conditions of the @media blocks around it, empty at the top, its selectors and
// its declarations.
type styleRule struct {
	media                   string
	selectors, declarations []string
}

// styleRules reads the rules of a style sheet that has no comments, in their order, without the frames of its animations.
func styleRules(css string) []styleRule {
	// A block that holds rules: the conditions around them, and whether it is one of keyframes.
	type block struct {
		media  string
		frames bool
	}
	var rules []styleRule
	around, from, quote := []block{{}}, 0, byte(0)
	for i := 0; i < len(css); i++ {
		switch c := css[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			head, outer := strings.TrimSpace(css[from:i]), around[len(around)-1]
			if strings.HasPrefix(head, "@") {
				around = append(around, block{strings.TrimSpace(outer.media + " " + head), outer.frames || strings.HasPrefix(head, "@keyframes")})
			} else {
				end := i + strings.IndexByte(css[i:], '}')
				if !outer.frames {
					rules = append(rules, styleRule{outer.media, splitOutside(head, ','), splitOutside(css[i+1:end], ';')})
				}
				i = end
			}
			from = i + 1
		case c == '}':
			around, from = around[:len(around)-1], i+1
		}
	}
	return rules
}

// splitOutside splits text at the separator where it is not in parentheses, brackets or quotes, without the empty parts.
func splitOutside(text string, separator byte) []string {
	var parts []string
	add := func(part string) {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	depth, from, quote := 0, 0, byte(0)
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == separator && depth == 0:
			add(text[from:i])
			from = i + 1
		}
	}
	add(text[from:])
	return parts
}

// declared is the last value that the rules give the property, as the cascade does with rules of one selector.
func declared(rules []styleRule, property string) string {
	value := ""
	for _, rule := range rules {
		for _, declaration := range rule.declarations {
			if name, said, ok := strings.Cut(declaration, ":"); ok && strings.TrimSpace(name) == property {
				value = strings.TrimSpace(said)
			}
		}
	}
	return value
}

var (
	elementName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]*`)
	classNames  = regexp.MustCompile(`\.([a-zA-Z_][a-zA-Z0-9_-]*)`)
	negations   = regexp.MustCompile(`:not\([^)]*\)`)
	anyOf       = regexp.MustCompile(`:(?:is|where)\(([^)]*)\)`)
)

// canStyle reports whether a rule of the selector can style one of the elements, or one that has one of the classes.
func canStyle(selector string, elements []string, classes map[string]bool) bool {
	// What the rule styles is named by the last compound of the selector: "b" of ".list .item>b".
	from, depth := 0, 0
	for i := range len(selector) {
		switch selector[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ' ', '>', '+', '~', '\t', '\n':
			if depth == 0 {
				from = i + 1
			}
		}
	}
	compound := selector[from:]
	if strings.Contains(compound, "::") {
		return false // a part that the element draws itself
	}
	if name := elementName.FindString(compound); name != "" {
		return slices.Contains(elements, name)
	}
	for _, list := range anyOf.FindAllStringSubmatch(compound, -1) {
		for _, one := range splitOutside(list[1], ',') {
			if slices.Contains(elements, elementName.FindString(one)) {
				return true
			}
		}
	}
	named := classNames.FindAllStringSubmatch(negations.ReplaceAllString(compound, ""), -1)
	// By an attribute, a state or nothing, it can be any element.
	return len(named) == 0 || slices.ContainsFunc(named, func(class []string) bool { return classes[class[1]] })
}

// classesOfTheTemplates are the classes that the templates of the web interface give the elements. A class that a template
// computes cannot be read, and fails the test.
func classesOfTheTemplates(t *testing.T, elements []string) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "web", "src", "*.ts"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the templates of the web interface are not there: %v", err)
	}
	attribute := regexp.MustCompile(`<(?:` + strings.Join(elements, "|") + `)\b[^<]*?\sclass=(?:"([^"]*)"|(\$\{))`)
	classes := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, ".test.ts") {
			continue
		}
		data, err := os.ReadFile(file) //nolint:gosec // The sources of the web interface.
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range attribute.FindAllStringSubmatch(string(data), -1) {
			if m[2] != "" || strings.Contains(m[1], "${") {
				t.Errorf("%s computes the class of a title, which this test cannot read: %s", file, m[0])
			}
			for _, class := range strings.Fields(m[1]) {
				classes[class] = true
			}
		}
	}
	return classes
}

// The web interface draws its text in the roles of the type scale in which the desktop draws it: each rule of its style
// here has the size and the weight of its role of the kit, and no other rule sets those of a title.
func TestTheTextOfTheWebInterfaceIsInTheRolesOfTheDesktop(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "web", "src", "theme.css"))
	if err != nil {
		t.Fatal(err)
	}
	sheet := styleRules(cssComment.ReplaceAllString(string(data), ""))
	var known []string
	for _, part := range []struct {
		selector     string
		role         kit.TextStyle
		size, weight bool
	}{
		{".item b,.rowopen b", kit.Type(kit.BodyLarge), true, true},
		{".item.notice[data-strong]>.grow>b", kit.Emph(kit.BodyLarge), false, true},
		{".taskrow[data-more-queued] b", kit.Type(kit.BodyLarge), false, true},
		{".taskrow b", kit.Emph(kit.BodyLarge), true, true},
		{".pcard b", kit.Emph(kit.TitleMedium), true, true},
		{".version .titleline code,.vrow .titleline code", kit.Type(kit.BodyLarge), true, false},
		{".item>.grow>code:first-child", kit.Type(kit.BodyLarge), true, false},
		{".version.inuse .titleline code", kit.Emph(kit.BodyLarge), false, true},
		{".envpick .envname", kit.Type(kit.BodyLarge), true, false},
		{".t-label-l", kit.Type(kit.LabelLarge), true, true},
		{".sectionlabel", kit.Type(kit.TitleSmall), true, true},
		{".grouphead .sectiontitle", kit.Emph(kit.TitleLarge), true, true},
		{".state h2", kit.Emph(kit.TitleLarge), true, true},
		{".dialog h2", kit.Type(kit.HeadlineSmall), true, true},
		{".dialog h2.sectionlabel", kit.Type(kit.TitleSmall), true, true},
	} {
		known = append(known, part.selector)
		var rules []styleRule
		for _, rule := range sheet {
			if rule.media == "" && strings.Join(rule.selectors, ",") == part.selector {
				rules = append(rules, rule)
			}
		}
		if rules == nil {
			t.Errorf("theme.css has no rule %q", part.selector)
			continue
		}
		if part.size {
			size := declared(rules, "font-size")
			rem, err := strconv.ParseFloat(strings.TrimSuffix(size, "rem"), 64)
			if err != nil || float32(rem*16) != part.role.Size {
				t.Errorf("%q draws its text at %q, want %g dp", part.selector, size, part.role.Size)
			}
		}
		if part.weight {
			if weight := declared(rules, "font-weight"); weight != strconv.Itoa(part.role.Weight) {
				t.Errorf("%q draws its text at the weight %q, want %d", part.selector, weight, part.role.Weight)
			}
		}
	}

	// A more specific rule must not take a title out of its role: every rule that sets the font of a <b>, a <code> or an <h2>,
	// by its element or by a class that a template gives one, is one of those above or of these.
	others := []string{
		"code",       // the size of code
		".t-title-l", // the title of the details
		".item b code,.rowopen b code,.pcard b code", // a name in code in the size of its title
		".t-title-l code",                    // the name of a plugin there
		".detailhead code.path",              // the path under it
		".pcard .lead .names .muted",         // the source under the name of a plugin, a span
		".docktitle",                         // the title in the dock of the tasks, body medium
		".envswitch .envname",                // the environment in the switcher of the rail, which is narrow
		".rail.expanded .envswitch .envname", // and in that of the open rail
		".envstrip .envname",                 // the environment in the strip of a phone
	}
	elements := []string{"b", "code", "h2"}
	classes := classesOfTheTemplates(t, elements)
	var found []string
	for _, rule := range sheet {
		one := []styleRule{rule}
		if declared(one, "font")+declared(one, "font-size")+declared(one, "font-weight") == "" ||
			!slices.ContainsFunc(rule.selectors, func(selector string) bool { return canStyle(selector, elements, classes) }) {
			continue
		}
		key := strings.TrimSpace(rule.media + " " + strings.Join(rule.selectors, ","))
		found = append(found, key)
		if !slices.Contains(known, key) && !slices.Contains(others, key) {
			t.Errorf("theme.css sets the font of a title by %q: give it its role above, or list it with what it styles", key)
		}
	}
	for _, selector := range others {
		if !slices.Contains(found, selector) {
			t.Errorf("theme.css has no rule %q that sets a font", selector)
		}
	}
}

// luminance is the relative luminance of a colour that is written as #rrggbb, as WCAG defines it.
func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	var channels [3]float64
	for i := range channels {
		value, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatalf("%s is no colour: %v", hex, err)
		}
		c := float64(value) / 255
		if c <= 0.03928 {
			channels[i] = c / 12.92
		} else {
			channels[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2]
}

// contrast is the WCAG ratio of two colours.
func contrast(t *testing.T, a, b string) float64 {
	t.Helper()
	high, low := luminance(t, a), luminance(t, b)
	if low > high {
		high, low = low, high
	}
	return (high + 0.05) / (low + 0.05)
}

// What the pages write is read in both themes: every text stands on a role that it has the contrast of WCAG AA against (4.5:1), and the
// icons on their shapes against that of a graphic (3:1). The pairs are those that pages.css draws, by the roles of the scheme.
func TestTheTextOfThePagesIsReadableInBothThemes(t *testing.T) {
	type pair struct{ text, ground, what string }
	texts := []pair{
		{"on-surface", "surface", "the page"},
		{"on-surface-variant", "surface", "the name of the gateway beside the mark"},
		{"on-surface", "surface-container-low", "the pane, and the address in it"},
		{"on-surface-variant", "surface-container-low", "what a page says under its title"},
		{"on-surface", "surface-container", "the title of a row"},
		{"on-surface-variant", "surface-container", "what a row says under its title, a hint, a caption"},
		{"on-surface", "surface-container-lowest", "a fingerprint or a link"},
		{"on-surface", "surface-container-highest", "a text field"},
		{"on-surface-variant", "surface-container-highest", "its placeholder, and the status of an error page"},
		{"on-secondary-container", "secondary-container", "a tonal button, a language that is not chosen"},
		{"on-primary", "primary", "a filled button, the language that is chosen"},
		{"on-error", "error", "the button that confirms a loss"},
		{"on-error-container", "error-container", "what went wrong"},
		{"primary", "surface-container-low", "an outlined button, on a pane"},
		{"primary", "surface", "an outlined button and a link, on a phone"},
		{"error", "surface-container", "the button of a row that asks first"},
		{"error", "surface", "the button of a row that asks first, on a phone"},
	}
	graphics := []pair{
		{"on-secondary-container", "secondary-container", "an icon on its shape or its tile"},
		{"on-primary-container", "primary-container", "the icon of what is well"},
		{"on-error-container", "error-container", "the icon of what is not"},
		{"on-surface-variant", "surface-container-lowest", "the button that copies"},
	}
	for _, dark := range []bool{false, true} {
		roles := schemeRoles(dark)
		for _, group := range []struct {
			pairs   []pair
			minimum float64
		}{{texts, 4.5}, {graphics, 3}} {
			for _, p := range group.pairs {
				if got := contrast(t, roles[p.text], roles[p.ground]); got < group.minimum {
					t.Errorf("dark=%t: %s on %s is %.2f:1 (%s), want %.1f:1", dark, p.text, p.ground, got, p.what, group.minimum)
				}
			}
		}
	}
}

// The style and the template agree on the classes of what they draw: a class that the template uses has a rule, and a rule that
// no page uses is not there to be forgotten.
func TestTheStyleAndTheTemplateAgreeOnTheirClasses(t *testing.T) {
	used := map[string]bool{"offscreen": true} // The class of the field that the script copies from.
	for _, m := range regexp.MustCompile(`class="([^"]*)"`).FindAllStringSubmatch(pageSource+pageSprite+string(logo), -1) {
		for _, class := range strings.Fields(m[1]) {
			if !strings.Contains(class, "{{") {
				used[class] = true
			}
		}
	}
	for _, class := range heroClasses() {
		used[class] = true
	}
	// The kind of what a page shows with a button that copies it: a fingerprint has rules of its own, and a link is the text of
	// a command.
	used["fingerprint"], used["link"] = true, true

	styled := map[string]bool{}
	for _, m := range regexp.MustCompile(`\.([a-z][a-z0-9_-]*)`).FindAllStringSubmatch(styleOfThePages(), -1) {
		styled[m[1]] = true
	}
	for class := range used {
		if class != "link" && !styled[class] {
			t.Errorf("the pages use the class %s, which the style does not draw", class)
		}
	}
	for class := range styled {
		if !used[class] {
			t.Errorf("the style draws the class %s, which no page uses", class)
		}
	}
}
