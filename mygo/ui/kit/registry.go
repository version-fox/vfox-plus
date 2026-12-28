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

package kit

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Role is what a node is, as an accessibility tree would say it.
type Role string

// The roles of the nodes.
const (
	RoleButton    Role = "button"
	RoleTab       Role = "tab"
	RoleListItem  Role = "listitem"
	RoleMenuItem  Role = "menuitem"
	RoleSwitch    Role = "switch"
	RoleTextField Role = "textfield"
	RoleText      Role = "text"
	RoleIcon      Role = "icon"
	RoleDialog    Role = "dialog"
	// RoleActions is the row of the actions of a dialog, RoleMenu the panel of a menu and RoleInput the line of text that a text field
	// holds: the census asks where they are.
	RoleActions Role = "actions"
	RoleMenu    Role = "menu"
	RoleInput   Role = "input"
)

// Node is what the census of a screen knows about one widget: where it is, what it is called and how its text is set. The
// widgets of the toolkit register one as they are made, when the registry of their window collects them (CollectText), and
// the census reads them as the window shows them (Registry.Snapshot).
type Node struct {
	// Role says what the widget is.
	Role Role
	// Name is the accessible name: the label, or the tooltip of icon buttons.
	Name string
	// Text is the text that a label shows.
	Text string
	// Size is the size in dp of the text of a label (before the text scale of
	// the user is applied) or of an icon, Weight the weight of the text, Color
	// the colour that the label or the icon was asked for, as it is before it
	// is drawn over what is behind it, and Mono says that a label is in the
	// monospaced font. They tell the census of a screen what it cannot read
	// from the image.
	Size   float32
	Weight int
	Color  s.Color
	Mono   bool
	// Natural is the width in dp that a text of a single line wants, which is more than its Rect when the text is cut
	// short with an ellipsis. It is 0 for a text that wraps.
	Natural float32
	// Lines is how many lines a label may have when it is limited to more than one, and Needs how many lines the text takes
	// at the width the label was drawn with: a label that needs more lines than it may have ends with an ellipsis. Both are
	// 0 for a label that has no limit or is limited to one line, which Natural tells.
	Lines, Needs int
	// Heading says that a text is the title of a group or of a card: it is copy, and the census counts it where it says that a text is
	// cut, whatever its size, where a name that a title of a row may be is not.
	Heading bool
	// Counted is the number, as it is written (`1,234`), that a text rolls as it changes: the label of a button or a chip that says a count
	// (ButtonSpec.Count, ChipSpec.Count) and the title of an item or of a group that does (ListItemSpec.TitleCount, TitleCount) are one text that
	// has a counter in it, and the digits of the counter are no text of their own, so that the census reads the label whole, as it reads a label
	// that says no number. This tells the number that the counter shows now, and is "" for a text that rolls nothing, a plain label among them.
	Counted string
	// Choice says that the widget is one of the alternatives of a group, a
	// segment of a button group or a filter chip, and not an action of its own.
	Choice bool
	// Position is where a list item sits in its list, and Holds the scope of the widgets in it (its title): a
	// widget is in the row if it has that scope, whatever else is drawn over the row.
	Position Position
	Holds    string
	// PadLeft and PadRight are the padding in dp at the sides of a row of a list: what the row holds is meant to be
	// inside it.
	PadLeft, PadRight float32
	// Rect is where the widget was drawn, in dp of the window. It is empty
	// for a widget that the window did not draw, as one scrolled out of view.
	Rect ui.Rect
	// Seen is the part of Rect that shows, inside the scroll containers around the widget: what a person can see of a text that is
	// partly scrolled away. Only texts and the lines of text fields have it. Clipped says that a scroll container cuts the text, in
	// part or wholly: its letters are drawn in part, and what is in the place of the rest is not theirs.
	Seen    ui.Rect
	Clipped bool
	// Enabled says whether the widget reacts to input.
	Enabled bool
	// Selected says whether the widget is selected or switched on.
	Selected bool
	// Modal says that the widget belongs to a dialog or a popup, which block
	// everything below them.
	Modal bool
	// Scope names what the widget is in: the title of the list item that holds it,
	// or "dialog", "tooltip", or the dock of the tasks.
	Scope string
	// Tooltip is shown when the pointer rests on the widget.
	Tooltip string
	// Initial says that a text is the initial of a name in an avatar, not copy: a name may be cut short without
	// being a budget failure.
	Initial bool
	// Excerpt says that a text is the start of data that is read in full elsewhere, which may be cut short too.
	Excerpt bool
	// El is the element of the widget, for a test that acts on it, as scrolling it into view.
	El ui.Element
}

// Registry collects the nodes of the widgets of a window for the census of its screens. Only tests read it: a window whose
// registry does not collect (CollectText, set before the view is made) registers nothing, and its widgets draw nothing for
// it. Finding a widget and pressing it is the ui.Tester's (Click, Focus, AccessByRole), which does it as a person does.
type Registry struct {
	// CollectText makes the widgets register, and the labels and the icons with them. A test sets it before the window
	// makes its view.
	CollectText bool

	entries   []*entry
	recording bool
	marks     []mark
	// leaving counts the entries whose views went (entry.gone).
	leaving int
}

// entry is a widget that the registry knows, for as long as the widget is in the window.
type entry struct {
	node Node
	live liveNode
	// opens says that the widget holds what it shows in a scope of its own: the nodes drawn inside it are in it.
	opens scopeOf
	// measure tells the label's natural width and the lines that it needs, as it paints.
	measure func(p *ui.Painter, r ui.Rect, n *Node)
	// gone says that the view that made the widget went, though the widget may be in the window still, as it leaves.
	gone bool
	// drawn says that the last snapshot drew it, and painted that some of it showed, which is what the snapshot saw of it.
	drawn   bool
	painted bool
	rect    ui.Rect
	seen    ui.Rect
	natural float32
	needs   int
}

// liveNode are the parts of a node that change, which a snapshot reads.
type liveNode struct {
	name, text        func() string
	counted           func() string
	enabled, selected func() bool
	color             func() s.Color
	position          func() Position
	holds             func() string
}

// scopeOf is the scope that a widget opens for the nodes drawn inside it.
type scopeOf struct {
	// name is the scope, or "" for none; holds names it as the title of a list item does, which follows it.
	name  string
	holds func() string
	// modal says that what is inside is in a dialog or a popup.
	modal bool
}

// opening reports whether the scope holds anything: the nodes drawn inside a widget that opens one are in it.
func (sc scopeOf) opening() bool { return sc.name != "" || sc.holds != nil || sc.modal }

// mark is a step of the painting of a snapshot: a widget painted, or the end of the widgets inside one that opens a scope.
type mark struct {
	en    *entry
	leave bool
}

// register makes el a node of the census, when the registry collects: n is what does not change, live what does. It
// returns the entry, which paints draws with; nil where the registry does not collect. The node goes with the component
// that made it.
func (k Ctx) register(el ui.Element, n Node, live liveNode) *entry {
	r := k.Env.Reg
	if !r.CollectText {
		return nil
	}
	n.El = el
	en := &entry{node: n, live: live}
	r.entries = append(r.entries, en)
	ui.OnCleanup(func() { r.went(en) })
	return en
}

// scope makes el, where the registry collects, a scope for the census: the nodes drawn inside it are in sc. It is no
// node itself. It returns the entry, which paints draws with.
func (k Ctx) scope(el ui.Element, sc scopeOf) *entry {
	en := k.register(el, Node{}, liveNode{})
	if en != nil {
		en.opens = sc
	}
	return en
}

// went notes that the view that made the widget went. The widget stays in the window while it leaves, as a dialog does
// while it fades out, and the census sees it there: the registry forgets it once it is gone from the window.
func (r *Registry) went(en *entry) {
	en.gone = true
	if r.leaving++; r.leaving > 64 {
		r.forget()
	}
}

// forget drops the widgets that are gone from the window.
func (r *Registry) forget() {
	r.entries = slices.DeleteFunc(r.entries, func(en *entry) bool { return en.gone && !en.node.El.Valid() })
	r.leaving = 0
	for _, en := range r.entries {
		if en.gone {
			r.leaving++
		}
	}
}

// Draws has draw paint el, a widget that a component draws itself, as a picture. Where the registry collects, the census
// knows el as a node of role, which name names, as a test finds a button: a role of "" adds none.
func Draws(k Ctx, el ui.Element, role Role, name func() string, draw func(p *ui.Painter, r ui.Rect)) {
	var en *entry
	if role != "" {
		en = k.register(el, Node{Role: role, Enabled: true}, liveNode{name: name})
	}
	paints(k, el, en, draw, nil)
}

// paints sets what el draws under its children and over them: under and over, either of which may be nil, and what the
// census learns of the widget en as el paints. The registry of a window that does not collect adds nothing.
func paints(k Ctx, el ui.Element, en *entry, under, over func(p *ui.Painter, r ui.Rect)) {
	if en == nil {
		if under != nil {
			el.Draw(under)
		}
		if over != nil {
			el.DrawOver(over)
		}
		return
	}
	reg := k.Env.Reg
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if reg.recording {
			reg.paint(en, p)
		}
		if under != nil {
			under(p, r)
		}
	})
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if over != nil {
			over(p, r)
		}
		if reg.recording && en.opens.opening() {
			reg.marks = append(reg.marks, mark{en: en, leave: true})
		}
	})
}

// paint notes where en is drawn, in a snapshot: where the layout put it in the window, which is not always where the
// painter is (a widget that a transition fades is painted in a layer of its own), and what the window shows of it. A
// widget that is drawn wholly outside what the window and the scroll containers around it show, as a line of a list
// scrolled out of view, does not show: mygo may draw it all the same, and the snapshot gives it no Rect, as one that is
// not drawn.
func (r *Registry) paint(en *entry, p *ui.Painter) {
	en.drawn = true
	el := en.node.El
	rect, shown := el.LayoutBounds(), el.Shown()
	if shown.W > 0 && shown.H > 0 {
		seen := ui.Rect{X: rect.X + shown.X, Y: rect.Y + shown.Y, W: shown.W, H: shown.H}
		en.painted, en.rect, en.seen = true, rect, seen
		if en.measure != nil {
			n := en.node
			if en.live.text != nil {
				n.Text = ui.Untrack(en.live.text)
			}
			en.measure(p, rect, &n)
			en.natural, en.needs = n.Natural, n.Needs
		}
	}
	r.marks = append(r.marks, mark{en: en})
}

// Snapshot returns the nodes of the window as it shows them, after a frame that paints every widget that the registry
// knows: the widgets in the order that it draws them, later ones on top of earlier ones (a dialog or a menu after the
// page), and those that it does not draw after them. One that does not show, as one scrolled out of view, has no Rect.
// frame runs the frame (ui.Tester.Frame). Each node is in the scopes of the widgets that it is drawn inside.
func (r *Registry) Snapshot(frame func()) []*Node {
	r.forget()
	r.marks = r.marks[:0]
	for _, en := range r.entries {
		en.drawn, en.painted, en.rect, en.seen, en.natural, en.needs = false, false, ui.Rect{}, ui.Rect{}, 0, 0
		if el := en.node.El; el.Valid() {
			el.Repaint()
		}
	}
	r.recording = true
	frame()
	r.recording = false
	var nodes []*Node
	var open []*entry
	// mygo paints a frame again when the atlas of its glyphs fills up: a widget that
	// it painted twice is one node, which holds where it was painted last.
	listed := make(map[*entry]bool, len(r.marks))
	for _, m := range r.marks {
		if m.leave {
			for i := len(open) - 1; i >= 0; i-- {
				if open[i] == m.en {
					open = append(open[:i], open[i+1:]...)
					break
				}
			}
			continue
		}
		if m.en.node.Role == "" {
			// A scope and no node.
			open = append(open, m.en)
			continue
		}
		n := m.en.read()
		for i := len(open) - 1; i >= 0; i-- {
			scope := open[i].opens
			n.Modal = n.Modal || scope.modal
			if n.Scope == "" {
				switch {
				case scope.holds != nil:
					n.Scope = ui.Untrack(scope.holds)
				default:
					n.Scope = scope.name
				}
			}
		}
		if !listed[m.en] {
			listed[m.en] = true
			nodes = append(nodes, n)
		}
		if m.en.opens.opening() {
			open = append(open, m.en)
		}
	}
	for _, en := range r.entries {
		if !en.drawn && en.node.Role != "" && en.node.El.Valid() {
			nodes = append(nodes, en.read())
		}
	}
	r.marks = r.marks[:0]
	return nodes
}

// read is the node of the widget, with what changes as it is now.
func (en *entry) read() *Node {
	n := en.node
	live := en.live
	if live.name != nil {
		n.Name = ui.Untrack(live.name)
	}
	if live.text != nil {
		n.Text = ui.Untrack(live.text)
	}
	if live.counted != nil {
		n.Counted = ui.Untrack(live.counted)
	}
	if live.enabled != nil {
		n.Enabled = ui.Untrack(live.enabled)
	}
	if live.selected != nil {
		n.Selected = ui.Untrack(live.selected)
	}
	if live.color != nil {
		n.Color = ui.Untrack(live.color)
	}
	if live.position != nil {
		n.Position = ui.Untrack(live.position)
	}
	if live.holds != nil {
		n.Holds = ui.Untrack(live.holds)
	}
	if en.painted {
		n.Rect, n.Seen = en.rect, en.seen
		n.Clipped = n.Seen.W < n.Rect.W-0.5 || n.Seen.H < n.Rect.H-0.5
		n.Natural, n.Needs = en.natural, en.needs
	}
	if n.Role != RoleText && n.Role != RoleInput {
		n.Seen, n.Clipped = ui.Rect{}, false
	}
	return &n
}

// Visible reports whether the widget has been drawn.
func (n *Node) Visible() bool { return n.Rect.W > 0 && n.Rect.H > 0 }

// Inside reports whether the node lies inside the other.
func (n *Node) Inside(other *Node) bool {
	return n.Visible() && other.Visible() &&
		n.Rect.X >= other.Rect.X && n.Rect.Y >= other.Rect.Y &&
		n.Rect.X+n.Rect.W <= other.Rect.X+other.Rect.W+0.5 && n.Rect.Y+n.Rect.H <= other.Rect.Y+other.Rect.H+0.5
}

// intersection is the part of a that is in b: empty where there is none.
func intersection(a, b ui.Rect) ui.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	right, bottom := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	if right <= x || bottom <= y {
		return ui.Rect{}
	}
	return ui.Rect{X: x, Y: y, W: right - x, H: bottom - y}
}
