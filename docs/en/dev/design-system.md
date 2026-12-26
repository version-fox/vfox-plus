# Design system

> [简体中文](../../zh-CN/dev/design-system.md)

vfox-plus follows [Material 3 Expressive](https://m3.material.io/), the 2025
evolution of Material Design that adds springs, a richer shape library, emphasized
typography and new components to Material 3. This document lists the tokens and
components the application uses, and where the mygo implementation
defines them.

## Colour

- Colour schemes are generated from a **seed colour** with the Material colour
  utilities, *tonal spot* variant, for light and dark themes, in the **2021**
  specification of the colour utilities, so that the application shows the
  same colours as the specification.
- The seed is the **desktop accent colour** when the user allows it and the
  desktop exposes one (XDG desktop portal `org.freedesktop.appearance
  accent-color`, falling back to the GTK theme), otherwise the colour chosen in
  Settings. The default is the orange of the vfox logo, `#F28C1B`.
- Large surfaces use the surface container roles, as the **layers** of the theme: the window, the panes that
  the pages sit on, and the items of the lists on them. The phone app and the web interface take small steps
  between them, about 1.05 in the contrast ratio of WCAG, which look like one tint: the window is `surface`, page
  panes `surfaceContainerLow`, list items `surfaceContainer`. The desktop shows panes with lists on them, which a
  person has to tell apart, and takes larger steps: in the light theme the window is `surfaceContainerHigh`, the
  panes `surfaceContainerLowest` and the list items `surfaceContainer` (steps of 1.23 and 1.16); in the dark theme
  the window is `surfaceContainerLowest`, the panes `surfaceContainer` and the list items `surfaceContainerHigh`
  (1.18 and 1.14). Prominent cards are `surfaceContainerHighest`. Primary, secondary and tertiary containers mark
  the avatars.
- **How bad something is** is said by the colour role, the icon and the weight of the title, so that it is never
  only a colour. What is wrong is in the error roles: its row is `errorContainer` with `onErrorContainer`
  (`kit.ToneError`), and the badge on its avatar is the filled error icon in `error`. What is to be looked at has the
  warning triangle in `tertiary` on its avatar, and a notice the information icon in `onSurfaceVariant`
  (`kit.Severity`, `kit.Badge`). The container of a warning is not `tertiaryContainer`: that role is green in most
  schemes, and a green row says that all is well. The badge sits at the lower end of the avatar, in a ring of the
  colour of the row, and is drawn over the avatar so that it does not cover its letters.
- Destructive actions use `error`: the button of the confirmation that asks before one is done. A button that only
  opens such a question, such as *Quit vfox+*, is a tonal button in every interface, so that the page does not shout
  before anything is asked.
- The web interface (the `--m3-*` variables of `mygo/gateway/webapp.html`) holds the 48 roles
  of the scheme of the default seed as literal values, and the test
  `TestTheColoursOfThePageAreTheSchemeOfTheSeed` in `mygo/gateway` fails when they are not the
  roles that `mygo/ui/mcu` computes for it. They are the colours of the page until it has read
  the scheme of the application ([`GET /api/theme`](remote-protocol.md#theme)), which it reads
  again when the application says that its colour changed.
  The pages that the gateway serves itself hold the same 48 roles in `mygo/gateway/pages.css`, under the same guarantee
  (`TestTheColoursOfThePagesAreTheSchemeOfTheSeed`; see [the pages of the gateway](#the-pages-of-the-gateway)).
  The phone app holds no table of colours: it computes the scheme from the same seed, with the
  same `ui/kit`, for the light or the dark appearance that the system shows.

mygo: `PaletteFor` in `mygo/ui/kit/theme.go`, computed from `mygo/ui/mcu` (a
Go port of the Material colour utilities, tonal spot). The layers are `Layers` there, the default as
the phone app has it and `Theme.StandApart` for the desktop (`newTheme` in `mygo/ui/app.go`).

## Shape

### Corner radius scale

| Token                  | Radius | Used for                                         |
| ---------------------- | -----: | ------------------------------------------------ |
| none                   |   0 dp |                                                  |
| extra small            |   4 dp | Inner corners of segmented lists, tooltips       |
| small                  |   8 dp | Pressed buttons, inner corners of button groups, chips |
| medium                 |  12 dp | Text fields, snack bars                          |
| large                  |  16 dp | Cards, menus, floating action buttons            |
| large increased        |  20 dp | Outer corners of segmented lists, plugin cards   |
| extra large            |  28 dp | Page panes, dialogs                              |
| extra large increased  |  32 dp |                                                  |
| extra extra large      |  48 dp |                                                  |
| full                   |  50 %  | Buttons at rest, search bars, tags               |

mygo: the `Corner*` constants in `mygo/ui/kit/draw.go`.

### Shape library and morphing

The expressive shapes of the
[Material shape library](https://m3.material.io/styles/shape/overview-principles)
give the interface its character:

- **Avatars** of plugins use a shape derived from a stable hash of the plugin
  name (9-sided cookie, 4-leaf clover, sunny, soft burst, 6-sided cookie, gem,
  pentagon, flower, puffy diamond, 4-sided cookie, arch, 8-leaf clover) and one
  of three colour pairs: primary fixed dim, secondary and tertiary container.
  Not secondary container, which marks selected list items, nor primary
  container, which some seeds (the vfox orange among them) make just as light.
  On it stand the letters of the plugin: two for each official plugin of vfox
  (`Go`, `Gr`, `Gv`, … as `core.Monogram` lists them), whose first letters are
  often the same, and the first character of any other name. Hovering spins the shape by 30° on the fast spatial spring. The phone app
  draws the avatars as the desktop does, in its lists as in the pictures, and
  the web interface
  gives a plugin the same shape and colours: it computes the same hash
  (`kit.StableHash`, FNV-1a over the UTF-16 code units) and clips the avatar to
  the SVG `clipPath` of the shape, which `mygo/gateway/webapp.html` holds. The
  test `TestTheAvatarsOfThePageAreTheShapesOfTheDesktop` in `mygo/gateway` fails,
  printing the line to paste, when one of them is not the shape of `ui/shapes`.
- **Empty and error states** show their icon on a large shape, and their parts come in one after another: the shape, the title, the body, the extra part and each of the actions rise into their places, each on a turn of its own, 30 ms after the one before it, so that the ways out of a message come in one after another as the items of a group do; a part that is not there takes no turn, and a part after the eighth turn is in its place from the start (the same on the web interface, `stateBlock`). A rise is a pose: it makes no layer and asks for frames only while it moves.
- **Colour swatches** morph from a circle into a flower, turning slightly, when
  selected.
- The **loading indicator** morphs through soft burst, 9-sided cookie, pentagon,
  pill, sunny, 4-sided cookie and oval.

Shapes come from `mygo/ui/shapes`, a Go port of `androidx.graphics.shapes`;
its `Polygon` and `Morph` types turn a shape, or a morph between two shapes,
into a path that the components of `mygo/ui/kit` draw.

### Shape morphing on interaction

Interactive elements change shape as they are used:

- Buttons are fully rounded at rest and their corners shrink to 8 dp while
  pressed.
- Connected button groups have fully rounded outer corners and 8 dp inner
  corners; the selected button becomes fully rounded and a pressed button's inner
  corners shrink to 4 dp.
- Segmented list items have 20 dp outer and 4 dp inner corners; the inner
  corners grow to 12 dp while hovered, pressed or selected.
- The trailing button of a split button becomes a circle while its menu is open.

## Typography

The application uses the platform's sans-serif font (Ubuntu Sans on Ubuntu, with
Noto Sans CJK for Chinese, in its Simplified Chinese forms: see
[Choosing the language](i18n.md#choosing-the-language)) and the Material 3 type scale. Material 3 Expressive
adds an **emphasized** variant of each role with a heavier weight, used for page
titles, list titles that need attention (the current
version) and card titles.

| Role                       | Baseline weight | Emphasized weight |
| -------------------------- | --------------: | ----------------: |
| Display, headline, title L |             400 |               500 |
| Title M, title S           |             500 |               700 |
| Body L, body M             |             400 |               500 |
| Label L, label M           |             500 |               700 |

mygo: `Emph` in `mygo/ui/kit/theme.go`.

The emphasis leads the eye on a page that has many rows. The title of a section of a page (`kit.SectionHeader`, and
`sectionHeader` of the web interface: *Needs attention*, *In use*, the activity, the terminals and the recent tasks of
the overview) is the emphasized title L, 22 dp at weight 500 in `onSurface`, where the title of a group inside a section
(`kit.GroupHeader`) stays the small title: a page of several sections reads as made of them. The title of a row that is
wrong or to be looked at, such as a finding that is an error or a warning or a project that misses versions, is the
emphasized body L; that of a notice is the baseline. The web interface gives the titles of its rows the same roles
(`mygo/web/src/theme.css`), a name in code at the size of its title, and a test of the gateway holds its style to the roles
of the kit (`mygo/gateway/pages_design_test.go`): a rule that sets the size or the weight of a `<b>`, a `<code>` or an
`<h2>`, or of a class that the templates give one, is listed there.

The supporting text of an item of a list, the lines under its title, is body medium, 14 dp in a line of 20: `kit.ListItem` draws it
so on the desktop and in the phone app, and the web interface gives it `.t-body` of `mygo/web/src/theme.css`, its body medium, which
a paragraph has too, with a path or a key in it set as code, in the 13 px of the monospace. What is meant to be small stays at 12:
the path of a project in the list of the projects, what an environment is, its state in the switcher of the rail, the state in the
task dock and the source on the card of a plugin, which the desktop draws in body small, and in the web interface the labels
(`.t-label`): of a field, the help and the error under a field, a caption, a badge and how far an installation has come.
The label of a group of chips, that of a facet of the versions and the count of the versions are label L, 14 dp
(`.t-label-l`).

## Copy and density

The three interfaces say as little as they can. A text earns its place when it helps a
person to understand, to judge or to act; what the layout already says is not said again.

- **A label is not explained.** A title and its control say what a row does. A line
  under it is for what the control cannot say: the value (`Default`), a consequence
  that a person has to weigh, or a limit that an error would name later. What a
  setting is, where it is stored and what a mirror is belong in the documentation.
- **A format is an example in the empty field** (`j17`, `17-system`, `KEY=value`), not
  a caption under it. The field names the mistake when one is made.
- **An empty list has no sentence.** It has what fills it: the button that names an
  alias, or an icon, a title and the action.
- **A page is not announced by a card.** Nothing counts what the list below it holds,
  and nothing is a shortcut to a page that the navigation reaches.
- **No pane waits for a choice.** Side by side, the list has its first item open, the
  one in use; the ways to add something besides the list are one menu, not a button each.
- **A section has a title and no caption, and a page has its title in the bar and no
  subtitle.**
- **A consequence is said once**, in the confirmation that asks, and not again in the
  row that opens it.
- **A name is explained where it is typed.** The guide of a plugin is in the dialog of
  the names, not in its options. The notes of a profile are the few sentences that no
  control says, at most three.
- **An icon tells rows apart.** Rows that start with the same icon have an icon that
  says nothing; the rows of a settings list each have their own.
- **A note that is not needed to act is a tip.** The path of a project, why an SDK was left
  out, what the lightweight mode does and how a notice gets into its group are the tip of a
  row or of an icon, and not a line under it. A mark that has no text has a tip, which names
  it for assistive technology. A row that holds what is the same as its neighbours (a plugin
  version that is the one in use, a time under a minute) says nothing.
- **What is not needed yet is folded, on a spring.** The projects that are fine, the resolved
  notices, the advanced settings and the details of an installation are one row with a
  chevron that turns. Nothing is disabled with a sentence: a row that cannot apply is hidden
  (the colour of the accent while the colour of the desktop is used).
- **An action that can be put back has no question, but an Undo.** Unsetting an alias does;
  uninstalling, reinstalling and removing a plugin ask, as undoing them would download them again.
- **The keys are in the tips.** Alt+N adds a plugin, Alt+V a version, Alt+R marks every notice
  as read; the tip of the button says so.
- **A row has one action.** The others are in its menu: a split button, or the overflow
  button. The segments of a segmented control are one action.
- **Sizes are the ones of the type scale** (11, 12, 14, 16, 22, 24, 28, 32, 36, 45 and
  57 px); the monospace of code, 13 px, is read as a size of its own.

### Budgets

The census of a screen is taken by `webheap -audit` for the web interface, and by `TestTheScreensAreWithinTheBudgets` for the desktop application
([how to take them](contributing.md#auditing-the-interface)). CI holds the web interface to the budgets with `vfxtool web-check`: the
seven pages (the four of its navigation, the registry of the plugins, the tasks and the notices) and thirteen scenes, in a real Chrome, 360 by 800, 412 by 915, 915 by 412, 740 by 360 and 1280 by 800 px
wide and high, in both languages and both colour schemes, 400 screens. It measures the rows of the table below but the four that
only the desktop has (the texts drawn over one another or beyond their control, the dialogs and the menus that a person cannot
reach, and the icons), and counts a page whole, below its fold too. Every page and every scene is held to every budget in English,
and to those of the layout in Chinese (below). The test draws every scene of
`censusScenes` (`mygo/ui/census_test.go`) in fourteen windows: 1280 dp wide in the light and in the dark theme, 700, 412 and 360 dp wide (the
narrowest that the application opens in), with the text that the system makes larger, 130 % and
150 % at 360 dp, 150 % at 412 dp, and 200 % at 360, 700 and 1280 dp, and in Chinese, 360 dp wide at
100 % and at 200 %, and 1280 dp wide. The scenes that end in a dialog, a menu or a tooltip are drawn in three windows more, the
shortest that the application opens in, 360 by 480 dp, at 100 % and at 200 %, and a window as short and 1280 dp wide: the
screen is reached in a window as tall as it needs, and the window is made shorter, as a person makes it, and a menu is opened
from a button that has been scrolled to. What a dialog has below its fold is counted there, too: its content is scrolled to its end,
and to the position between its start and its end, as the list of a page is. It fails when one of them is over a budget. A dp of the desktop is
a px of the web interface. A page that is taller than the windows (the settings, the options of a plugin, the lists of the
plugins and of the distributions of Java: up to 9 500 dp at 200 %) is drawn in a window as tall as it is, so that what it
has below the fold is counted, too; a page that has a list with more rows than any window shows (the versions of Node.js)
is counted by the rows that it shows, and a list that scrolls (that one, and the distributions of Java in their dialog) is
drawn at its end, too. A screen is held to:

| Census | Budget |
| ------ | -----: |
| Texts under the contrast of WCAG AA (4.5:1; 3:1 for large text) | 0 |
| Page wider than its window | no |
| Page taller than its window (what is below the fold is not counted) | no |
| Controls under 24 px | 0 |
| Sizes off the type scale | 0 |
| Rows of a list with two buttons that have words on them | 0 |
| Lists in which three rows or more start with the same icon | 0 |
| Sentences of eight words or more | 3 |
| Small lines of four words or more | 3 |
| Titles, the texts of controls and of tooltips that an ellipsis cuts short, in a line or in the lines they may have | 0 |
| Controls and texts that a row of a list holds and that are drawn beyond its padding | 0 |
| Texts drawn over one another (a field's label is a little over the line that it holds, and its letters do not touch it) | 0 |
| Texts drawn beyond the control that they are the label of | 0 |
| Dialogs and menus that have their actions, or their panel, where a person cannot reach them | 0 |
| Icons that the table of the icons does not have (desktop only) | 0 |

A path counts as one word, on every system, as the data that it is. What vfox wrote, such as the message and the advice of a
finding, is data too and counts as no sentence: the web interface marks it `data-vfox`, and the desktop marks the line that
shows its start `kit.Excerpt`.

The Chinese windows are held to the budgets of the layout, and not to the two of the copy (the sentences and the small
lines), which count the words as English has them: a character of Han is a word for the census, and a sentence of eight
of them is a short one. A language that has no spaces has another way to be too wide for its room, a word that is
all one run of characters, and what breaks a word at any character (see *Long words* below) is what it breaks by.

**Larger text.** The text of the system may be larger, up to 200 %, which the budgets promise, and the
largest that a system offers is 225 % (the "Make text bigger" of Windows), where the screens are drawn, too; the budgets hold at every
size in every window. What holds text is as wide as the text: where there is no room for it, a
control goes under the text that it was beside (the end of an item of a list, the actions of the
header of a page and of a dialog), a group of segments gives up its padding and its icons and then
is a dropdown (the tabs, the theme, the language, the filters, the addresses of the pairing), and a button, a chip,
a tag, the name of a choice, the title of a group and of a card, the choice that a dropdown shows and an entry of a menu go on as many lines as
they need, and are not cut by an ellipsis. A text field is as high as its label and its line need (56 dp at 100 %), and the
label of it is as wide as its line, which a button beside it leaves; the label is copy, and goes on as many lines as the room of
the field needs, and the field is as high as they are ("Project directory" wants 252 dp of the 232 that the field of the dialog that
uses a version in a project has, at 200 % in a text that is wider by two fifths, and is two lines). The title of a group and of a
card are copy, and the census counts them where it says that a text is cut, as it counts the text of a tooltip, which is the name of
its button and goes on as many lines as it needs. What has a room that does not grow is read at 130 % at the
most, and smaller where the longest of its labels does not fit the room, down to 100 %: the labels of the navigation bar, which
has a quarter of the window for each of its four destinations, those of the rail, which has its 96 dp, and the letters of the
avatars and of the tiles of projects (`kit.InitialText`), whose shapes do not grow. The bar is as high as its labels are, which a font may
set higher than they ask (Noto Sans, and the font that the Han characters of a Chinese label fall back to, by 2 to 3 dp): it grows by
that, and is not a height that holds a line as high as it was meant to be. So is each item of the rail, and the count of a badge is as
large as they are.

**Short windows.** A window may be as short as 480 dp, which is less than the dialog of the mirrors or of the pairing is at 100 %.
A dialog keeps its title and its actions where they can be pressed, and what is between them scrolls; a menu is as tall as the room
that the side of its button with the most has, and scrolls (`kit.Menu`). The census asks it (`Census.Spilling`): the actions of a
dialog are drawn, in the dialog and in the window; the panel of a menu is in the window; nothing of a dialog is drawn wholly
outside it. A browser may be shorter still, as that of a phone in landscape is: the web interface places its menus the same way,
and its navigation rail draws itself closer and scrolls ([the window](ui-spec.md#window-and-navigation)).

**Long words.** A word that has no space to break at, a name, an address, a path or a link, and that is
longer than its room, breaks at any character (`kit.Breakable`, which an item of a list does for its
strings): it is not cut with an ellipsis, it does not stick out of what holds it, and what is beside it
goes under it before it is broken, so only a word that does not fit alone is. A box that holds such a
word has to be told it may be narrower than the word (`MinWidth(0)`): the least width of a box in a row is
that of its longest word, and it carries up through every box that holds it.

The widths that follow the text are measured (the segments, a button, the lines of a fingerprint, the room
of an item) or grow with the text scale (a field, the cards of the registry), and none is a width that was
measured once with one font. The census takes 200 % in the narrowest window, in one of the rail and in the
widest, which are the three layouts, and 130 % and 150 % where the room is the least. The layouts do not
promise that what holds at 200 % holds below it, so the sizes in between are looked at and not assumed:
`TestTheScreensAreWithinTheBudgetsAtEverySizeOfText` takes 115, 130, 150 and 175 % in four widths, in English and in Chinese, when
`VFOX_PLUS_CENSUS_SWEEP=1` asks for it, which CI does on every platform and the sandbox does; run it after a change of a
layout to know before the push.

**Fonts.** Nothing of the layout is written for the width of Ubuntu Sans, which the pictures are in: the
widths follow the text as the font sets it. That is shown, and not said.
`TestTheScreensAreWithinTheBudgetsInTheFontsThatTheSystemChooses` draws the scenes in what the system gives for `sans-serif`
and `monospace` (its log says which font that is on the machine that runs it), and
`TestTheScreensAreWithinTheBudgetsInTheWidestFontsThatTheSystemHas` in the three widest of the families that systems and
desktops set their interface in (Verdana, DejaVu Sans, Geneva, Inter and the like, as the text engine measures them; its log
says how much wider than `sans-serif` each is). Both take the narrowest window at 100 % and 200 %, and the widest. Verdana
is the widest of the fonts of text that every Windows and every Mac has, 15 % wider than Segoe UI and 10 % wider than the
system font of macOS, and the test fails on those systems where it is not among the fonts that it tries. The widest of every
family that the engines list is not the choice: that is Segoe Script, Zapfino and an emoji font, which no screen is set in. The
widest of them is drawn in Chinese, too (360 dp at 100 % and at 200 %, and 1280 dp), where what is not Chinese on a screen, the
names of the SDKs, the versions and the paths, is set in it, and the Han characters in the font that the system chooses for them.

**Text that is wider than any font.** No system sets its interface in a font wider than Verdana, and a translation is wider
than that: German, Finnish and Russian set the same words in a third to a half more characters than English (the W3C leaves a
third, and more for what is short). No machine has the font that would show it, so
`TestTheScreensAreWithinTheBudgetsInATextThatIsWider` makes the text wider by letter spacing, as the tools of pseudo-localization
do (`kit.Tracking`, which the labels draw and every layout that measures a text measures with, calibrated on a line of English in the
font of the machine): by two fifths at every size of text, in 360 dp at 100 %, 150 %, 200 % and 225 %, at 700 and at 1280 dp at 100 % and
200 %, in English and in Chinese. The machines that CI takes are held to a width of text that no font of theirs has. This is how the labels of the navigation bar and of the rail, a text field and the entries of a menu
were found not to hold.
CI takes the census where the text engine and the fonts are not those of Linux, and in more than one version of each, so that
the layout is held in them and not assumed to hold: on Windows Server 2025, Windows Server 2022 and Windows 11 on ARM, where
DirectWrite has Segoe UI and Arial for `sans-serif` and Cascadia Mono, Consolas and Courier New for `monospace`, and on macOS
26, macOS 15 and macOS 15 on Intel, where Core Text gives the system font and its monospaced kind. There is no Ubuntu Sans on
those, so that the census itself is in the font of the platform. On Linux the job installs the fonts that the desktops set
their text in (Adwaita Sans, Cantarell, Noto Sans, Inter, Open Sans, Roboto, Lato, Liberation Sans and FreeSans) beside DejaVu
Sans, which the runners give for `sans-serif` and which found a chip that the others did not. The screens are within the
budgets in all of them. What the census trusts is what the text engine measures: `TestTheScreensAreWithinTheBudgetsMeasureWhatTheyDraw`
draws the labels of the navigation bar, at the weights and sizes that it uses, in the default family and in the widest, once as wide as
they want and once in a box of the width that the engine measured, and fails when the box cuts one or the width is not the one that
is drawn: it has found no label, on any platform that CI takes, that a box of the measured width cuts. The census holds a text to that
width to 0.05 dp, as the engine ends a line with an ellipsis for any width that it has less than the text wants. A dp of slack, which
the census had, hid a label that was short by 0.4 dp: *Settings* drawn as *Settin…* in the bar on macOS, in Verdana (which has a
regular and a bold, so that the weight of 500 is drawn as bold) at 200 % in 360 dp, where CI measured it at 72.26 dp on the three Macs, and its slot had 72.

## Motion

Material 3 Expressive replaces durations and easing curves with **springs**.
*Spatial* springs move, resize and reshape and may overshoot; *effects* springs
change colour and opacity and never overshoot. Each comes in three speeds:
fast for small components, default for partial-screen changes, slow for
full-screen changes. All springs have unit mass.

| Spring          | Expressive (damping ratio / stiffness) | Standard |
| --------------- | -------------------------------------: | -------: |
| Fast spatial    |                              0.6 / 800 | 0.9 / 1400 |
| Default spatial |                              0.8 / 380 | 0.9 / 700  |
| Slow spatial    |                              0.8 / 200 | 0.9 / 300  |
| Fast effects    |                               1 / 3800 | 1 / 3800   |
| Default effects |                               1 / 1600 | 1 / 1600   |
| Slow effects    |                                1 / 800 | 1 / 800    |

vfox-plus uses the **expressive** scheme:

| Element                                              | Spring            |
| ---------------------------------------------------- | ----------------- |
| Button, button group, split button and list shapes   | fast spatial      |
| Hover spin of avatars, selection of colour swatches  | fast spatial      |
| The pulse of the icon of a setting that changed; the pop of a colour swatch and the ring of the one that is chosen ([settings](#settings-in-motion)) | fast spatial (the swell and the return, the pop, the ring), default effects (a swatch fades in) |
| The colours of the page going to those of another theme (web) | slow effects |
| Navigation rail expanding and collapsing             | default spatial (its width; web: a label goes across and along on the fast and the default one, [the motion of the frame](#the-motion-of-the-frame)) |
| Navigation indicator growing, icon fill              | fast spatial / fast effects |
| The pill of the selected destination going to another (web) | fast spatial (the edge that leads), default spatial (the edge that follows) |
| Ring, ripple and light of what is pressed            | default spatial (the ring and the spread of the ripple), default effects (the ripple as it fades) |
| Dialogs growing from the control that opened them    | default spatial (move, and scale on the web; the window on the desktop), slow effects (fade) |
| Menus unrolling from where they meet their anchor    | default spatial (scale on the web; the window on the desktop), default effects (fade) |
| Page transitions (fade through, shared axis)         | web: slow effects to fade through, default spatial along an axis; desktop and phone app: default spatial, as the new view arrives |
| The step of a dialog or a sheet that has more than one (the plan, a group that is made) | web: default spatial along the axis, default effects to fade in; desktop and phone app: default spatial, as the new view arrives. The size of the dialog that the step needs: default spatial (the width on the desktop and the phone, the height on the web). The buttons that change with the step: default spatial on the desktop and the phone (the room, the pose and the opacity on one spring), default effects on the web (the fade) |
| Progress of the wavy indicator, wave amplitude        | default spatial / default effects |
| The parts of a task (the mark, the stages, the wave), the row of a task that comes, the dock as it grows and folds | fast spatial (a shape that pops, the shake), default spatial (the ring, the head of the wave, the rise of the row, the room of the dock), fast effects (colours), default effects (the fade of the row); the mark, the stages and the wave are awake on touch ([the tasks and the dock](#the-tasks-and-the-dock)) |
| A row that comes to a list or goes from it, and a part that comes to a page or goes from it (a section, a line), as a notice that is marked | default spatial (the room that it takes), default effects (web: it fades) |
| The rows and the tiles of the projects: the rows that come in, the tile that leans, turns and shakes, a project that is added or removed | default spatial (the rise, the flight from the button, the room), fast spatial (the lean, the turn and the shake of the tile), default effects (web: the fade); the tiles are awake on touch ([the projects](#the-projects)) |
| Loading indicator morph                              | 0.6 / 200, every 650 ms, plus a 4666 ms rotation |

A spring keeps its velocity when its target changes mid-flight, so interrupted
animations stay smooth. Where an API only accepts a duration and a curve
(dialogs), the spring is sampled into a curve over the time it needs to settle;
page transitions, which bring their own curves, last as long as the slow effects
spring needs to settle.

The desktop moves as its **Animation** setting (`motion` in the
[settings](architecture.md#settings)) says: **System**, the default, moves on the
springs unless the desktop asks for less motion; **Full** moves whatever the
desktop asks; and **Reduced** moves nothing: springs jump to their target and
indeterminate indicators stop. In no setting do its views give way with a
transition, since the layers that a transition draws its children in cost memory
([memory](memory.md#motion-and-memory)): the old view goes at once, and, while the
interface moves, the new one arrives in its place on the default spatial spring,
rising 24 dp, or sliding 30 dp from its side where the views share an axis. That is
a pose, which builds nothing, lays nothing out and draws no layer, where a GPU draws the
window. Where the processor draws it, what is as large as a page (the view that arrives, the
sections of a page and its pictures) is moved by its offset from where the layout puts it
instead (`Left` and `Top`, which move it and nothing beside it; `kit.MoveBy`), which lays it
out again in each frame in which it moves: a pose is a transform, which the software renderer
paints point by point over all that it moves, so that the frames in which a page came in cost
three times as much with one. The rows of the details of a plugin and of the notices are as
wide as the page, and are moved so too (`pages.Arrival.Wide`). Other rows, tiles and the parts of
a message are small, and are posed either way. The window is told
how much to move too (`ui.Context.SetMotion`: as the desktop asks, fully or less), so that
what mygo animates itself, as the springs, the poses, the scrolls and the routers, follows
the setting like the rest. A dialog grows from the control that opened it and goes back into
it, and a menu unrolls from where it meets its anchor and rolls up again ([surfaces](#surfaces)); each fades
while it moves. Where the processor draws the window they only fade, and the scrim of a dialog does so by its
colour: an opacity of the whole backdrop would be a layer as large as the window in each frame.
While the window moves less (Reduced, or System with a desktop that asks for it), it is at its
size at once and fades in; a dialog goes at the smaller scale at once,
fading out, and a menu goes at once.

A row that comes to a list or goes from it is what moves without a transition: the rows of *Needs attention* on the overview
and of the page of the [notices](ui-spec.md#notices) are made with `kit.CollapseRows`, which has a row that goes collapse the
room that it takes on the default spatial spring, clipped to that room, while the rows after it follow, and has a row that
comes grow in the same way. Only the room moves and the row is painted where it is, so no layer is made (a test of the kit
counts them), and the desktop and the phone have it with their transitions off. Where values go to their targets at once
(reduced motion), the rows come and go at once too. The rows of a virtual list go at once, as measured, so the page of the
notices on the desktop changes in place and arrives as the other pages do. The web interface folds its rows the same way,
on the default spatial spring while they fade on the default effects spring, and as its page is no virtual list it moves a
notice that changes its group, and a group that comes or goes, too.

A part that is no row of a list, but comes to a page or goes from it as what the page holds changes, moves the same way: the
section of the [groups of projects](ui-spec.md#groups-plan-backup-and-the-smaller-tools) that is there while there is a group,
the line that says that a group has no project, the group of the paired devices of the phone, the notice of a licence that
opens under its name and the line that says that no licence has the words that were searched. On the desktop and the phone they
have `kit.CollapseRoom` (the room that `kit.CollapseRows` has a row collapse, for a part of any shape): put on the element
that is built for the part inside `ui.Show` or `ui.DynamicOn`, it has the room of the element grow from nothing as it arrives and
collapse to nothing as it leaves, clipped to that room, and draws no layer (a test of the kit counts them). A column keeps its gap
until the element that leaves has been taken out, so that the gap would jump at the end: the element carries the space below
it in its own padding or margin, and it goes with it. `kit.Collapsible`, which opens and closes a part at the choice of the
person, moves the same way in every theme, the desktop's and the phone's included: it puts `CollapseRoom` on its content, so
that the room of the content grows and collapses on the default spatial spring, clipped to that room and with no layer, and the
content is shown and hidden at once where less motion is asked for (`collapsible_test.go`). The page that a window
is made with does not move: it arrives as a whole. The web interface folds the same parts as the rows of its lists, with `.nrow`.

A dialog or a sheet that has more than one step moves from one to the next as pages that share an axis do (the shared axis of the
[transitions](#transitions) below): the plan has its field and then its preview, and a group that is made asks for its name and
then shows the group. The step that is further on comes in from the end and fades in, and a step back comes in from the start;
the first step, which the dialog opens with, does not move, since the dialog itself arrives. The web interface moves a step by
40 px with `.sheetstep` (`Sheet.step` of `overlay.ts` says where a step lies in its flow, and the style sheet runs `vtFromEnd` or
`vtFromStart` with `fadeIn`, on the default springs of space and of effects), the desktop and the phone with `kit.SwitchView`,
as an offset of 30 dp that draws no layer. The dialog goes to the size that the new step needs on the default spatial spring, and the
buttons that change with the step (*Back*, *Preview*, *Apply*) cross-fade where they swapped at once: those of the step that goes lose
their room and fade out while those of the step that comes take theirs and fade in. The desktop and the phone spring the width
(`pages.StepRoom` and `pages.Crossfade`), since a dialog there is as wide as what it holds and the field of the plan is wider than its
preview; the web interface springs the height (`plan-motion.ts`), since its sheet has a width of its own
([the plugins in motion](#the-plugins-in-motion)). Where less motion is asked for, a step is in its place at once, the dialog is as large
as the step at once and the buttons change at once.

These are held to the springs by tests that look at the frames and not at the end. `vfxtool web-check` records, in every frame
that Chrome draws after a click, where the parts that are to move are and how opaque they are (`getBoundingClientRect`,
`getComputedStyle` and `getAnimations`, in `shared/tooling/internal/chrome/motioncheck.go`), and fails unless the frames saw a
part between where it began and where it came to rest, in several frames, going one way and past its end by no more than a spring
that overshoots does, and the page runs no more animations afterwards than before; with the browser made to ask for less motion
(`prefers-reduced-motion`), no frame may see the part on its way, and a part that arrives is in its place in the first frame that has it
([the flows](contributing.md#auditing-the-interface)). The tests of the desktop and the phone step the clock of the window a
frame at a time and look, in some frames, at a position, a height or an opacity between its start and its target; at the target
once the spring has settled, with nothing still animating; and, where the window moves less, at the target at once.

The web interface is such an API: CSS has durations and curves, no springs. Its
`--sp-*` variables are the six springs, each as `--sp-NAME-t`, the milliseconds
that it needs to settle, and `--sp-NAME`, its step response sampled into a
`linear()` curve with as few stops as keep the line within 0.6 % of the curve.
Every `transition` and `animation` takes its time and its curve from them; a
dialog scales in on the default spatial spring while it fades in on the slow
effects spring (a menu: the default effects), which makes two animations. A test in `mygo/gateway` recomputes the
variables from `kit.Expressive` and fails, printing the lines to paste, when they
differ, and when a declaration has a duration or a curve of its own (the wavy
progress and the loading indicator, which run until the work is done, are the
exception). A browser without `linear()` keeps the Bézier curves that the page
had before. The phone app takes the springs from the same theme. When the system asks for less
motion, it follows that, as the desktop does in its System setting: its springs jump to their
target.

mygo: the springs of `mygo/ui/kit/motion.go` (`Ctx.Animate`, and `Spring.Step` in the
pictures), drawn only while they move, so the window is idle when nothing changes.

An animation does not change the size of a text from frame to frame: every size that text
is drawn at is a font of its own, whose glyphs and metrics stay in memory, and mygo draws
text under a scale at the size that it shows at, at eight sizes to an octave while the
scale changes ([memory](memory.md#motion-and-memory)). Text that grows or shrinks a
little, as the floating label of a field does, is drawn in one of its type sizes and
scaled by a transform, which makes a few such sizes on the way. Where the way is long, as
that of a node of the map that grows out of nothing, only what is filled grows, and the
words keep their size and fade in.

### Transitions

On the desktop and in the phone app only the arrival of the new view is drawn, for the memory that
the layers of a transition cost (see above).

- Between top-level destinations: **fade through**. The web interface also has the elements of the page that comes enter one
  after the other, and the pill of the navigation fly to the new destination ([the motion of the frame](#the-motion-of-the-frame)).
  The bar of the phone app lays its destinations along one axis, so the page of the tab that it chooses is a **shared axis**
  along it, from the side that the tab is on ([the chrome of the phone app](#the-chrome-of-the-phone-app)).
- From a list to one of its items on narrow windows, a plugin or a project: **shared axis**, horizontal.
- Between plugins or projects in the detail pane: **fade through**.
- The [task dock](#task-dock) collapses into and out of the page.
- Between the steps of a dialog or a sheet that has more than one (the plan, a group that is made): **shared axis**,
  horizontal; the step that is further on comes from the end, one that goes back from the start, and the first does not move
  (see above). The dialog goes to the size of the step on a spring, and its buttons cross-fade
  ([the plugins in motion](#the-plugins-in-motion)).
- A row of a list of notices that is marked collapses out, and those after it follow (see above).
- A part that comes to a page or goes from it as what the page holds changes (the section of the groups of projects, the
  line that says that a group has no project, the paired devices of the phone, the notice of a licence): the room that it
  takes **collapses** and grows, as that of a row does (see above).
- Pages opened from the application's own routes (licenses): **fade forwards**.

### The primitives of motion

A page does not make motions of its own: it takes these five, which the desktop, the phone app and the web interface have
in common, on the springs above and with the same numbers. The tests of the web interface hold `breath` and `roll` to the
tables of the tests of the kit (`breath_test.go`, `counter_test.go`), and its springs to the style sheet. What depends on how
awake a page is takes it as two plain numbers, an energy from 0 to 1 and a phase in seconds, and not as the awake clock that
gives them.

| Primitive | What it does | Spring | A page uses it for |
| --- | --- | --- | --- |
| Entrance | The first 8 items of a group come in one after another, 30 ms apart, each from 12 dp below its place and transparent; the items after the eighth are in their places from the start | default spatial (the rise), default effects (the fade) | the cards, rows and tiles of a page that has just been shown, once, as it arrives |
| Counter | The digits of a number that changes roll as the wheels of an odometer do: the old digit goes up and out, fading, and the new one comes in from below; a number that goes down rolls the other way. The places roll from the right, 25 ms apart, and a place that does not change does not move | fast spatial (the travel, which goes past its place by 9.5 % of a line and back), fast effects (the fade) | a number that changes while it is seen: a count, a size, the length of a queue |
| Lift | An element rises 2 dp, and its shadow grows by 2 levels of the scale of elevation, while the pointer is over it or the keyboard has the focus on it; a finger lifts nothing | fast spatial (the rise), fast effects (the shadow) | a card or a tile that opens something |
| Breath | A shape that is awake swells by up to 6 % and turns by up to 3° to either side; it never gets smaller, and at an energy of 0 it is exactly the shape that was drawn. Each shape has a phase of its own (`BreathPhase`), so that neighbours are not in step | none: a swell of 3.6 s with a flutter of 1.37 s on it, and a drift of 5.3 s with a wobble of 2.1 s, times the energy | a shape that a picture or an avatar draws large enough to be seen breathing, while the page is awake |
| Reorder | A row or a tile that the layout moves, as another one comes or goes or the list is sorted again, glides to its new place from where it was drawn, and does not jump | default spatial | a list or a grid that is sorted, filtered or grouped while it is seen |

How a page calls them:

| Primitive | Desktop and phone app (`mygo/ui/kit`) | Web interface (`mygo/web/src/motion.ts`) |
| --- | --- | --- |
| Entrance | `Stagger(k, el, i)`; `Entrance(k, i)` gives its `Part` for an element that other motions move too (`Pose`) | `enter(element, index)`, once for each item that comes: a call plays one entrance, so it is made for the nodes that are new and not at each render, which keeps the nodes |
| Counter | `Counter(k, value, style, color)`, where `value` returns the number and follows the signals that it reads | `count(host, text)`, which keeps one counter for each host, for a page that renders again; or `new Counter(host, text)`, then `set(text)` |
| Lift | `Lift(k, el, over, level)`; `LiftOnHover(k, el, level)` for an element that nothing else follows the pointer over; `NewLift`, whose `Part` and `Shadow` go with the other motions of an element | `lift(element, { level })`, once for each element (asked again, it gives what it gave), which returns what takes it away again; the element has no `transform` of its own and does not clip its overflow (`overflow`, `contain: paint`, `content-visibility`), since the shadow is a layer inside it |
| Breath | `Breath(energy, phase)`, `BreathPhase(seed)`, and `BreathPath(dst, cubics, r, rotation, energy, phase)`, which draws a shape of the shape library | `breath(energy, phase)`, `breathPhase(seed)` |
| Reorder | `ReorderRows()` as an option of `ListGroup`; `Reorder(k)` as a style of a row or a tile that a `ui.For` with a key makes | `flip(elements, change)`: `elements` lists the rows before and after `change`, which makes the page anew; the same node, or the same `data-flip`, is the same row |

All five keep to the same rules:

- **Nothing runs at rest.** On the desktop an entrance, a counter and a lift are springs, which have the window draw a frame
  only while they move; a breath is a function of an energy and a time, which asks for no frame, and the awake clock does while
  it is awake. In the web interface a motion is a Web Animation whose keyframes are the spring itself, sampled once per 1/60 s
  from its exact solution, so that the compositor plays it without the script: there is no timer and no
  `requestAnimationFrame`, and nothing is left running after the end.
- **Less motion is in place at once.** Where the theme or the desktop asks for less motion (`Theme.Still`), or the browser
  does (`prefers-reduced-motion`), an entrance, a counter and a lift play nothing: the item is in its place, at its number or
  lifted in the first frame, a row does not glide, and a breath is exactly the shape that was drawn, as the energy is 0 where
  nothing moves.
- **They move the item itself.** The desktop moves it by its live pose and its live opacity, which restyle and lay out nothing
  (mygo takes each of the two once for an element, so `Pose` gives an element those of several motions: translations add,
  scales and opacities multiply); the web interface moves it by `transform` and `opacity` and by nothing else, so the shadow
  of a lift is an element inside the card whose opacity fades, and no `box-shadow` that is animated. They do not use the
  transitions of the toolkit, whose layers cost memory (see above). An element that fades is drawn into a layer for as long as
  it fades, which was measured: an entrance of eight cards that have a background each made eight layers, one as each began to
  fade, and none after.
- **They are for what is seen to move.** The entrance takes the first 8 items of a group, since what is further down is not
  seen to arrive and the entrance would last as long as the list is long; the whole of it lasts 0.55 s on the desktop and the phone
  (7 × 30 ms, and the 339 ms that the default spatial spring takes to come within a tenth of a dp of its place, `kit.RisePrecision`:
  a rise that is let go on until it is within a thousandth of a dp, the toolkit's own precision, takes 633 ms, and draws some 17 frames
  that move a part by less than a tenth of a pixel) and 0.7 s on the web interface (7 × 30 ms, and the 487 ms that its keyframes take
  to settle). A counter is named for assistive technology by its number, whole, and
  the tests of the screens read it as one text and not as its digits: the web interface has the number in a text that is not
  seen, and hides the digits that are seen. A number that gains a place or loses one is as wide as the longer of the two while
  it rolls, and takes its own width once it has.

Each has a test that steps the clock a frame at a time and looks at the frames, not at the end (`stagger_test.go`,
`counter_test.go`, `lift_test.go`, `breath_test.go` and `reorder_test.go` in `mygo/ui/kit`; `motion.test.ts` in the web
interface, with Web Animations that keep what they were asked to play): that the item starts where it should and moves one way;
that it goes past its end by no more than its spring does; that it is at its end once the spring has settled, with no frame
asked for; and that it is in its place in the first frame where less motion is asked for.

### The overview and the page of the notices

The [overview](ui-spec.md#overview) and the page of the [notices](ui-spec.md#notices) are made of the primitives above and add
no spring of their own. They take the same numbers on the desktop (`mygo/ui/overview_motion.go`), in the phone app
(`mygo/phone/screens/overview_motion.go`) and in the web interface (`mygo/web/src/overview-motion.ts`, `icon-turn.ts` and `calm.ts`):

| What moves | How | Spring |
| --- | --- | --- |
| The parts of the page, as it is shown | They come in one after another, in the order of the page: the header (the title and the refresh button), the title of the activity with the way to all the tasks, the picture, the tasks that run, the title of *Needs attention*, each of its rows, the way to all of them, the title of *In use*, and what it holds. A page numbers its parts as they are made, and the entrance takes the first 8; the others are in their places from the start. A part that is made within 1.4 s of the first (`EntranceBurst`: what the page makes as it is shown, and what its data brings while the page is awake for its entrance) takes its turn. One that comes later is no part of the arrival: a row grows in on the room that it takes (below), anything else is in its place at once. What holds a control gets the pose, and not the control, which has a pose of its own as it is hovered or pressed | default spatial (the rise of 12 dp) |
| None of them fades | On the desktop and the phone the parts rise and do not fade, the pictures of the installations and of what is in use as the rest: a part is as wide as the page or as large as a picture, and a fade would draw it into a layer as large as it, for as long as it fades, and leave the toolkit's scratch image of that size behind (the three on the Home page that CI reads, the header and the titles of two sections, were 1.6 MB of what the heap had allocated 3 s after the page was shown; the entrance of the twelve notices made 75 layers). The web interface, which draws opacity on the compositor at no such cost, keeps the fade of the parts that are not as large as a picture and fades them on the default effects spring | default spatial |
| A notice that is marked | Its row collapses out and the rows after it follow; on undo it grows back ([above](#motion)) | default spatial |
| The groups and the rows of the page of the notices | As the page is shown, the title of each group, the section of the findings that are ignored and the first 8 rows under them rise 12 dp into their places one after another, 30 ms apart, and do not fade (`pages.Arrival` on the desktop; on the phone `Arrival.Rise` gives the rows of the list their turns, and a group is a part of its own). The 9th row and a row that comes after the page was shown, as a notice that is marked takes its place in another group, are in their places at once | default spatial |
| The choice between the map and the lists | The view that is chosen rises into its place from 24 dp below it, and the one that was there goes at once; the view that the page is made with is in its place from the first frame. The desktop and the phone draw no transition ([above](#transitions)) and move only the new view; the web interface fades the old one out and the new one in, on the slow effects spring, while the new one rises | default spatial (the rise), slow effects (the fade of the web interface) |
| The picture of another function | The picture that takes the place of another one, as the task that it shows is of another function ([the pictures of the functions](#the-pictures-of-the-functions)), rises into its place from 24 dp below it, and the one that was there goes at once. It does not fade, which would make a layer as large as the picture; the picture that the page is made with is in its place from the first frame, and with less motion the new one is there at once. The work of the same family stays in its picture | default spatial (the rise) |
| The refresh button | Its icon turns, a turn a second, linearly, while the page loads. When the loading ends it goes on to the next whole turn that is at least 45° ahead, with the speed that it had, and comes to rest upright, going a few degrees past (9.5 % of the way and back). Where nothing moves it does not turn | fast spatial |
| The mark of what has nothing to do | A shape of the library, the sunny one (8 rays), with the icon on it, breathes while it is awake: beside the title of *Needs attention* where nothing needs it (32 dp, an icon of 16 dp), as the leading mark of the row that says it in the phone app (40 dp, 24 dp), and as the badge of the empty page of the notices (112 dp, an icon of 48 dp). It is awake as it comes (the entrance of 0.6 s, which has no tail after it), while the pointer is over it or moves over it, and for the tail of its platform after that; then it is exactly the shape that was drawn. A window that is hidden or has lost the focus stops it at once. It adds no words | breath, awake clock |

The counts that the page says in words roll: that of the title of a group (`New · 12`), of the button that lists every notice (`Show all 12 new`) and of the line of the tasks
that wait (`10 more queued`). What reads the page still reads each of them whole, as one text. Which numbers of the pages roll, and which do not, is in [the system, the
navigation and the palette in motion](#the-system-the-navigation-and-the-palette-in-motion); the count on the badge of the destination is the navigation's and not the page's.

Each has a test that steps the clock a frame at a time (`overview_motion_test.go` in `mygo/ui` and in `mygo/phone/screens`;
`overview-motion.test.ts`, `icon-turn.test.ts`, `calm.test.ts` and `overview-wake.test.ts` in the web interface, on a fake clock): the parts set off a step
after one another and come to rest in that order within the 1.4 s; none goes past its place by more than its spring does; the
icon turns 5.76° a frame and rests upright; the mark rests as its entrance ends, is awake while it is touched and for the tail after, stops while the
window is hidden, and (on the desktop and the phone) allocates nothing at rest and 3 times a frame while it is awake; and with less motion everything is in
place in the first frame, and the window asks for no frame. The frames that these parts cost are held to the budgets of the
[surfaces](#surfaces): 5 ms at the median and 9 to 12 ms at the 95th percentile for the parts coming in with the pictures awake, 7 to 8 ms
and 9 to 11 ms for the view that rises (budgets: 8 and 16). Where the machine has other work, the test widens the budgets by as
many times as a frame of the page at rest costs more than 5 ms, three times at the most, so that what the machine takes is not counted against the parts.
The first 42 frames of a page that is shown are not among them: the shell moves the page into its place as a whole, which costs the
software renderer 22 ms a frame, with the parts that come in one after another and without them.

### The chrome of the phone app

The bar of tabs, the pairing screen and what a finger holds or pulls take the springs of the table above and add none of their own.
The phone draws no transition (`Theme.Transitions` is off, [above](#transitions)), so each of them moves an element by its pose,
which makes no layer and lays nothing out (a page or a view that arrives where the processor draws the window moves by its offset,
`kit.MoveBy`), and none of them fades a container: the only fade is the one that the entrance of the
pairing form brings with it.

| What moves | How | Spring | Where |
| --- | --- | --- | --- |
| The page of a tab that the bar chooses | It slides in 30 dp from the side of the bar that the tab is on (a tab to the right of the one that was shown comes from the right, one to its left from the left), and the page that was there goes at once. A destination of another environment rises 24 dp instead (fade through), and the page that the app starts on does not move. The indicator of the bar and the fill of its icon are the kit's ([above](#motion)) | default spatial | `tabShell` in `root.go` |
| The form of the pairing screen, as it is shown | The status, the last computer, the explanation, the field, the buttons that read a link and the buttons that connect come in one after another, 30 ms apart, each rising 12 dp as it fades in (`kit.Stagger`) | default spatial (the rise), default effects (the fade) | `pairing.go` |
| The preview of the camera | It opens out of the button that asked for it, as a container does that turns into another: its room grows from nothing under the three buttons while it sinks from the top of *Photo* and widens from the width of that button to its own (on a phone the buttons stack and it only moves), and what it holds is clipped to the room. It goes back into the button as it is turned off, after 100 ms where a code was read, which the code takes to pop out of its frame. It makes no layer | default spatial | `pairOpening` in `pairing_camera.go` |
| The code that was read | A disc of the primary colour with the icon of the code pops in where the frame of the preview was (9 % past its size, and back), and 120 ms later flies along a way that bends 36 dp to the side away from the field, shrinking to 55 %, to the icon of the field of the link, and goes into it: the link is put in the field and the dialog that asks to trust the computer opens as it lands. Where nothing moves nothing flies, and neither does a picture that was chosen, which has no frame | fast spatial (the pop), default spatial (the flight), fast effects (it goes) | `pairing_flight.go` |
| A pairing that worked | The disc of the primary colour pops in the dialog, the check is drawn in it along its path 60 ms later, and the dialog closes 180 ms after the check is whole. It closes at once where nothing moves, and where another link waits | fast spatial (the disc), slow effects (the stroke) | `pairing_check.go` |
| A card that a finger holds | The card of the last computer takes the shape of a held thing while the finger is down, as the buttons do: its corners go to the largest radius (28 dp) and it shrinks to 0.97 of its size; it springs back, going past its shape, as the finger lifts. A hold of 500 ms is a long press, which copies the address of the computer (*Copied.*) and lets the card go | fast spatial | `hold.go` |
| A list that is pulled | The list of the environments in its dialog stretches under the finger, the indicator turns while the computer answers, for 600 ms at the least, and lets go on a spring. `refreshable` is what a list takes to do the same | the toolkit's own | `refresh.go` |
| The command palette | The kit's dialog: it grows from the search button that opens it and goes back into it where a GPU draws the window, and fades where the processor does, as in the tests of the phone | default spatial (the growth), slow effects (the fade) | `kit` |

Each is in place at once where the theme or the desktop asks for less motion (`Theme.Still`), asks the window for no frame once it
is over, and adds no word to the interface. The words keep their size but for two scales, the 0.97 of a card that is held and the
narrowing of the preview in a window that is wide enough for the three buttons to sit in a row; neither enlarges what it holds by
more than a spring goes past its end, so that the glyph atlas takes at most one more size of the few texts that they hold
([memory](memory.md#the-motion-of-the-chrome)).

Each has a test that steps the clock a frame at a time and reads the frames (`tabs_motion_test.go`, `pairing_motion_test.go`,
`pairing_camera_motion_test.go`, `refresh_test.go` and `palette_motion_test.go` in `mygo/phone/screens`): where it starts and
that it moves one way; that it goes past its end by no more than its spring does; that it makes no layer (but for the fades of the
form) and asks for no frame once it is over; and that with less motion it is in place in the first frame. The tests of the phone
draw with the processor, so the growth of the palette from its button is kept by the tests of the kit and not by theirs. What a
frame of each costs the software renderer at 360 dp, at the median and at the 95th percentile (budgets: 8 and 16 ms): the form coming in
3 and 5 ms, the preview opening 7 and 9, the code popping and flying 4 and 6, the tab sliding 6 and 8, the card held 3 and 5; at
1280 dp, a width that no phone has, the preview and the slide take 10 ms at the median.

### Settings in motion

The [settings](ui-spec.md#settings) are made of the primitives above and add no spring of their own. The desktop
(`mygo/ui/settings_motion.go`), the phone app (`mygo/phone/screens/settings_motion.go`) and the web interface
(`mygo/web/src/settings-motion.ts` and `theme-fade.ts`) take the same numbers, and a client moves only what it has: the phone has no
colour swatches, no update row and no backup, so it has none of their motion; it has no theme switch either, but its colours
flow as those of the theme below do when the system turns light or dark. A touch sets each off and each is
awake only while it moves ([awake on touch](#awake-on-touch)): once it ends no timer, no `requestAnimationFrame` and no tick is left,
and a pulse, whose hold is the one timer that it sets, is over in half a second.

| What moves | How | Spring | Where |
| --- | --- | --- | --- |
| The groups of the page, as it is shown | The first 8 groups (the title of a section and its list; on the phone a section of the tab) rise 12 dp into their places one after another, 30 ms apart, and do not fade; the rest are in their places from the start. The group of the paired devices of the phone takes no turn, since the computer names the devices later: it grows in where it is, as a row does, and the sections after it come in as they do without it | default spatial | the desktop and the phone app. The web interface has the entrance of all its pages (`enterPage`, [the motion of the frame](#the-motion-of-the-frame)), whose first 8 units are the head of the page, the titles of the groups and the rows of their lists |
| A setting that changed | The icon of its row swells to 1.12 (`kit.PulseScale`) and goes back 120 ms later (`kit.PulseHold`), once, a little past its size each way: the row says that what it holds was changed, and by what, without a word. A change that the person makes pulses as the row shows it, before the computer has answered; one that the computer makes (another device, or the computer itself) pulses once the page has read it. The value that a row is made with, the first thing that the computer says, and a value that is read again as it was are no change. A change that comes while the icon pulses takes over from where its scale is (the desktop and the phone) or is left to finish (the web interface). The pulse is a scale, of the icon to 1.12 and of the row around it to 1.02 (`kit.PulseRowScale`), which makes no layer: the words of the row move by a few dp with it | fast spatial | all three. Every row that holds a setting says so, those of the configuration, of `github.baseUrl` and of `storage.sdkPath` among them: its icon swells and the row with it, and the rows of the configuration of the phone app, which have no icon, swell as a whole |
| The colour swatches | Each of the 8 pops in from half of its size, past its size and back, as it fades in, 30 ms after the one before it. The one that is chosen pops again, and a ring of its own colour grows out of its edge (from 20 to 24 dp from its middle, 2 dp thick, 2 dp of the page between the two), which goes back into the swatch as another is chosen. The ring is drawn beyond the box of the swatch, as the layer of a press is, and takes no room | fast spatial (the pop and the ring), default effects (the fade) | the desktop, which is the one that has swatches |
| The theme | The colours of the page go from those of the old theme to those of the new one. The colour of every role (`--m3-*`, 48 of them) is made a `<color>` that the browser knows (`CSS.registerProperty`, once), and the root takes a `transition` of all of them for the length of the fade, so that each element goes from its old colour to its new one, and what the page draws with them follows. It is no page transition: no picture of the old page is blended with the new, which would make a layer of the page. One timer, 50 ms after the spring has settled, takes the `transition` away and has the canvases, which read the colours of the page, draw them again as the fade ends. Nothing is left running, and a person who asks for less motion, and a browser without `CSS.registerProperty`, get the new colours at once. On the desktop and in the phone app the colours of the theme that the window shows flow into those of the chosen one on the same spring (`Env.choose`, `mygo/ui/kit/themeflow.go`): the palette and the layers go colour by colour through OKLab (`Palette.Mix`, `Layers.Mix`), so that a light surface does not pass through a muddy middle on its way to a dark one, in about 22 frames at 60 Hz, and the window asks for frames only while they flow. The rest of the theme (`Dark`, the springs, the text scale, the fonts) is the chosen one's from the first frame of the flow. The colours change at once for the first theme that the application chooses, for a window that has painted no frame, for a theme that moves nothing (`Theme.Still`) or where the desktop asks for less motion, and for two themes that look the same; a theme that is chosen while a flow runs goes on from the colours that are shown. It makes no layer and sets no timer, and asks for no frame at rest; a frame of the flow costs what a frame of an at-once change costs (2.6 against 2.2 ms rasterised, on a page of 24 rows with buttons and chips), for about 22 frames. What the engine draws itself (the text inside a field, the scroll bars, the tooltips, the focus ring) takes the colours of the chosen theme at once, as the flow starts, and the pictures that are keyed on `Dark` change at once too | slow effects (367 ms) | the web interface, the desktop and the phone |
| The links of *About* | They lift 2 dp, with their shadow, while the pointer is over them or the keyboard has them, as a card does ([Lift](#the-primitives-of-motion)); a finger lifts nothing | fast spatial (the rise), fast effects (the shadow) | the desktop and the web interface; the phone has no such links |
| The notes of a release, and the preview of a backup | The dialog (on the web, the sheet) opens from the control that asked for it, as every dialog does ([surfaces](#surfaces)), and its lines come in one after another, the first 8, 30 ms apart, each from 12 dp below its place. The notes stay the dialog and the sheet that they were, with the keys that the end-to-end scenarios find them by | default spatial, default effects | the desktop and the web interface |
| The bar that undoes a backup | It comes up from 64 dp below its place and goes a few dp past it and back, and its *Undo* pulses once: the snack bar of the kit and of the web interface, which the settings use as it is | fast spatial | the desktop and the web interface |
| The page of a machine without vfox | The four ways out (*Install vfox*, *Locate vfox…*, *Retry*, *Installation guide*) come in one after another, each in a holder of its own | default spatial, default effects | the desktop |

**What the rise costs.** A group rises without a fade, since the fade of an entrance is a layer as large as what fades, for as long as
it fades ([memory](memory.md#the-settings-and-the-memory)), and a group is as large as a section of the page: a fade of the sections
costs the software renderer 25 ms a frame. Where a GPU draws the window a rise is a pose; where the processor does, a group is laid out
where it rises from, as a page that comes in is (`kit.MoveBy`), since a pose is painted point by point over all that it moves. It adds
nothing to the page coming in as a whole, which every page does (`kit.SwitchView`): on three runners of CI a frame of it took 3.0 to
5.1 ms at the median both with the groups rising and without them (1.01 to 1.05 times), and the groups are in their places by the time
that the page is. On the phone, whose tab slides in from the side as a whole, a frame took 0.85 to 1.5 ms with the sections rising and
0.89 to 1.5 without them (0.96 to 1.05 times).

**The colours of the page, on the web.** The elements that have a transition of their own for their background or their text (the items
of a list, the buttons of a segmented control) run it on the colour of the role as it moves, so they follow the page with the time of the
fast effects spring behind it, as they do where a person points at them. That is cheap (the page held 60 frames a second through the
fade, in Chrome) and it is kept. Reading the colours of the roles and making them known are done apart, all of the first and then all of
the second: each registration makes the style of the whole page stale, and a read after it is worked out again for every element, which
made the first click take 270 ms when each role was read and then registered, and 3 ms when they are not (`theme-fade.test.ts` keeps the
order). The scenes that the web interface draws on a canvas are not faded: they read the colours of the page when they draw, and draw
again as the fade ends.

Each has a test that steps the clock a frame at a time and reads the frames (`settings_motion_test.go` in `mygo/ui` and
`settings_motion_awake_test.go` in `mygo/phone/screens`, `settings-motion.test.ts` and `theme-fade.test.ts` in the web interface, with
Web Animations that keep what they were asked to play and a fake clock): the groups set off in the order of the page, 30 ms apart, from 12
dp below their places, and are in them once their spring has settled, going past by no more than it does and making no layer; the swatches pop in the
order of the row and the one that is chosen has its ring, and the one before it loses it; the icon swells to 1.12 once and is back at 1,
what is changed twice takes over from where it is, and the first value that a page reads does not pulse; the links lift 2 dp and come
down; the lines come in 30 ms apart and the first 8 only; the fade reads before it registers, takes its `transition` away after it and
is taken over by a second change in its middle; and with less motion everything is in its place in the first frame, nothing pulses and
the window asks for no frame. A window that has lost the focus or is hidden asks for none of them (the desktop and the phone: their
springs end, and no timer is left to wake them again); what the web interface plays are Web Animations that end by themselves within
half a second, and the fade, 417 ms after it begins. The cost of the groups is held by a test of its own on each (the page, or the tab,
coming in with the rise and without it, whose frames may not cost more than 1.25 times those of the other (on the phone the two windows are drawn one frame after the other, so that the load of the machine falls on both), and, on the desktop, the
frames after it that are the groups' alone, which are held to the budgets: `TestTheRiseOfTheGroupsAddsNothingToAFrameOfThePageComingIn`,
`TestTheFramesOfTheSettingsAreWithinTheBudgets`); the pulse, the swatches, the links and the notes are held to the budgets as well.

The frames, on the software renderer of the tests on three runners of CI, at the median and at the 95th percentile (budgets: 8 and
16 ms; they allow 2.5 times the frame at rest, and stretch on a slower machine):

| Frame | Desktop, 1280 × 800 dp | Phone app, 360 × 800 dp |
| --- | --- | --- |
| A setting changing, its icon pulsing | 2.6 to 5.2 and 6.7 to 10.4 ms | 0.8 to 1.4 and 1.1 to 3.0 ms (0.8 to 1.2 and 1.2 to 2.4 where nothing moves) |
| A colour chosen, its ring growing | 2.9 to 5.2 and 7.5 to 13.3 ms | |
| A link lifting | 2.0 to 3.2 and 3.7 to 7.7 ms | |
| The notes of a release opening | 5.0 to 7.8 and 9.8 to 15.1 ms | |
| The groups, as the page is shown, with the page coming in as a whole | 3.0 to 5.1 ms (3.0 to 5.1 without them) | 0.85 to 1.5 ms (0.89 to 1.5 without them) |
| The groups, rising alone | | 1.0 to 1.6 and 2.1 to 3.6 ms (0.9 to 1.5 and 1.3 to 2.5 at rest) |

A frame at rest allocates nothing on either. A frame in which an icon pulses allocates 4 times on the desktop, which the toolkit takes
to draw an icon that is scaled, and none on the phone. The web interface draws no frame of its own: in Chrome the click that changes the
theme starts 37 transitions and one animation of the pulse, the colours go on the 367 ms of the slow effects spring at 60 frames a
second, and nothing is left running once the transition has been taken away.

### The tasks and the dock

The [list of the tasks](ui-spec.md#tasks) and the [dock](ui-spec.md#task-dock) are made of the primitives above and add no spring of their own. The desktop and
the phone app draw them with one set of parts (`mygo/ui/pages/task*.go`, `dock.go` and `dockline.go`, which `mygo/ui/tasks.go` and `dock.go` and
`mygo/phone/screens/tasks*.go` and `dock.go` use); the web interface draws the same parts on canvases of its own (`mygo/web/src/task-draw.ts`, `task-shapes.ts`,
`task-parts.ts`, `tasks.ts`, `dock.ts`, `dock-count.ts` (the rolling number of the dock, as a directive of lit-html around `count` of `motion.ts`) and `tasks.css`), with the same numbers. The numbers that are plain functions (the shape of the wave, how far the stages have
come, the pop of the mark, the rings, the shake) are in `taskmotion.go` and `task-motion.ts`, and a test holds the web interface to the Go code, to 2·10⁻⁶ on golden
tables and to the digit on the constants (`TestTheNumbersOfTheMotionOfTheTasksAreTheWebInterfaces`, `task-motion.test.ts`); another holds its copy of the shapes of the stages and of the morphs
between them (`task-shapes.ts`) to the shape library, to a thousandth (`TestTheShapesOfTheTasksOnThePageAreThoseOfTheDesktop` of `mygo/gateway`, which writes the file again where
`VFOX_PLUS_WRITE_TASK_SHAPES=1` is set).

A task has three drawn parts, each a small drawing with an awake clock of its own ([awake on touch](#awake-on-touch)), in the colour roles of the theme and with depth: a
soft shadow under what stands on the card, and a thin light on the upper edge of the line.

| Part | What it is | What it does |
| --- | --- | --- |
| The mark (32 dp) | A disc that leads the row and the dock, with a face of its own for each state, so that the six states read differently at a glance | *Waiting*: a hollow hourglass on a quiet disc (`surfaceContainerHighest`); in the list, a task that waits has its place in line in a chip instead, as it had. *Running*: the shape of the stage that the installation is at (the shapes of the stages, below) turning inside a ring that fills as the download comes, on a `primaryContainer` disc; as the stage changes it morphs into the shape of the next one. *Succeeded*: the disc turns to `primary` as the check (`onPrimary`) draws itself, 80 ms after the disc has come in from half of its size, and two rings of light (`primary`) go out of it, the second 140 ms after the first, with six motes (`primary` and `tertiary`, in turn). *Failed*: the disc turns to `errorContainer` with an exclamation mark (`onErrorContainer`), a flash of `error` goes out of it, and it shakes once (5 dp, ten swings a second, dying out on the slow spatial spring). *Cancelled*: a slashed circle on a quiet disc; nothing moves. A hovered mark breathes and its glyph sways |
| The stages (installations only) | Four shapes of the [shape library](#shape-library-and-morphing), 14 dp each and 6 dp apart, one for each stage that vfox says it reaches: resolve (the cookie of 6 sides), download (the sunny one), verify (the pentagon) and unpack (the clover of 4 leaves) | Each is a ghost (`outlineVariant`) until the installation comes to it; then the shape grows into the ghost on a spring that overshoots (fast spatial) and is filled in `primary`, and the download fills the second one by its share. A row that fills at once, as on a task that ended, fills in turn, 45 ms after the shape before it (`StageStep`). The shape that the installation is at breathes ([breath](#the-primitives-of-motion)), a row that the pointer is over sways, each shape on a clock of its own; the stage where the task failed is `error` |
| The wave | A wavy line 4 dp thick, with a wavelength of 36 dp, in a room 26 dp high: `primary` as far as the task has come, and the track in `secondaryContainer` beyond it, with 5 dp between them | Its **amplitude and speed follow the progress**: it is flat where the work begins, 3.5 dp high at its largest half way (`sin(πp)^0.6`, and not under 0.15 of it while the task runs, since a download that is done is still unpacked), and flat again as the work ends, so that a task that is done lies as straight as its track; it runs from 0.8 wavelengths a second to 2.2 as the end comes nearer. Work that does not say how far it has come has 0.7 of the amplitude and 1.3 wavelengths a second. A bead rides the wave at its head in a light of its own (6 dp, and 3.5 more at full energy), and four motes leave it one after another and drift back along the line, each on a clock of its own. A failure turns the line and the track to `error` and `errorContainer` |

What each state does to the page, all on the springs of the toolkit:

| What happens | What moves | Spring |
| --- | --- | --- |
| A task is queued after the list was shown | Its row rises 12 dp into its place (`RowRise`) from 0.96 of its size (`RowScale`) and fades in, once. The rows that the list was shown with are in their places from the start, and so is every row where less motion is asked for. The row rises from below its place, and not from the control that queued the task | default spatial (the rise and the scale), default effects (the fade) |
| A task runs | The mark takes the shape of its stage and its ring fills as the download comes; each stage fills as vfox says it; the wave swells and speeds up with the progress. The three hold themselves awake for as long as the task runs | fast spatial (a stage as it pops), default spatial (the ring and the head of the wave), fast effects (the colours) |
| A task succeeds | The mark rings its check; the stages fill in turn; the wave runs to its end and lies flat. What shows how far the task has come stays for `Afterglow`, 1.4 s (the time of the check and the rings, and a moment to read *Done* by), and then **folds away**: the room that it takes shrinks, so that the row of a task that ended is as high as any other. A row that is made after its task ended is made as it rests: the check drawn, no ring, no stages and no wave | default spatial |
| A task fails | The row shakes once: the first kick pulls it 3 dp to one side (`RowShake`), the next to the other, each a new target of the fast spatial spring and a little less than the one before, and it comes to rest; the mark shakes and flashes as above, and the stage where it failed and the wave turn to `error`. They stay for the afterglow and fold away like those of a task that succeeded, and what vfox said is in the row, as before. A row that is made failed does not shake | fast spatial |
| A task is cancelled | The mark goes to its slashed circle. Nothing rings or shakes, and what shows how far the task had come folds away after the afterglow | default spatial |
| The dock | It grows into the page as the first task comes and folds out of it as the work ends, with the page, the snack bars above it gliding as the dock changes in height (`Env.Dock`, which the desktop gives the live height of the card). It is one card for a task that runs, fails and succeeds, so that its mark, stages and wave animate from one state to the next; the stages and the wave are a part that folds in and out of it (*Running* and *Succeeded* only), and its row of buttons is as high as the largest of them whatever it holds (48 dp), so that the card does not change its height as *Cancel* goes with the end of the task. After a success with nothing else to say the card stays on the task for the afterglow, its mark ringing the check, then folds away. The phone gives its parts the tail of a finger (`DockMotion`) | default spatial (the room that it takes) |

**Awake.** The parts are awake on touch ([above](#awake-on-touch)): as the row is shown (the entrance of 0.6 s, with no tail after it), while the pointer is over the row or moves over it (not
only over the part), for a moment on a key or a scroll on the row and as the keyboard comes within it, and when the task changes state. The tail is the platform's: 2 s on
the desktop, 3 s in the phone app and 8 s in the web interface. After it the parts draw no frame, set no timer and ask for no tick. A task that runs holds its parts awake
for as long as it runs (`kit.TouchState`; the web interface holds its clocks alike), which is the one case of an awake part that nothing touches, and the tail begins as the
task ends. Awake, the parts draw at the rate of the awake regions (30 frames a second), but for the mark and the stages, which ask for the rate of the display for an event
(the check and the rings, the shapes that fill in turn) and for as long as it lasts. A window that is hidden or has lost the focus stops them at once. With less motion nothing
moves and a state shows as it is reached: the wave is a still line in the shape of its progress, the stages are filled to where the task has come, and the mark shows its face,
the check drawn and no ring.

**The counts of the dock roll.** The line under the title of the dock (`Downloading 42% · 1 more running · 2 queued`) wraps between its parts, and each part that says a number
is a `kit.Counted` line: the numbers of the other tasks that run and of those that wait roll their digits as they change, as one task ends and another begins, written with the
separators of thousands (`1,234`), and the whole line is the name of the row, so that assistive technology, the tests and the census read it as the text that it is. Each part is cut
at the number that its message writes (`kit.SplitNumber`), so that a language that says the number inside its sentence (`另有 1 个运行中`) reads right. A count that goes from
nothing to one, or from one to nothing, is a part of the line that comes or goes, and does so at once; only a number that stays and changes rolls. The web interface does the same
with `count` of `motion.ts`. Which other numbers of the pages roll is in [the system, the navigation and the palette in
motion](#the-system-the-navigation-and-the-palette-in-motion).

**The rows give way.** The rows below a row that comes slide down to give way to it, those below a row that goes slide up into the room that it leaves, and a row that
moves in the order, as a task begins or ends, glides to its new place. It is the list's own glide (`ui.List(...).MoveAnimation(pages.RowGlide(k))`, on the default spatial
spring): a pose of the rows that are in view, which makes no layer and asks for no frame once they are in their places. A scroll is not glided, and where less motion is asked
for they are in their places at once. The list is virtual, so its rows cannot take room as they grow in (`kit.CollapseRoom`, which is how the
lists of the projects give way, does nothing in it), so they glide (`tasks_glide_test.go`). The web interface has the same move (`flip` of `motion.ts`). The list of the
phone app begins with an empty row, which assistive technology does not read, so that a task that is queued at the top has a row above it and rises as the others do
(`taskListHead`).

**The end of the row of a tool of a project turns into the next one.** Where the task of a tool ends, its bar shrinks to nothing toward its start, without overshooting, as what takes
its place (the check of a version in effect, or the button that puts the tool right) pops in from nothing on the fast spatial spring, both poses with no layer, while the room of the
end narrows on the default effects spring (`endMotion` and `endRoom` of `pages/tools.go`, `end-motion.ts` on the web). A task that begins shows its bar at once, and where less motion
is asked for the end changes at once. In the phone app the end of a row is under its text while the task works and beside it after, so the bar goes in the same frame as the task
and only what takes its place pops in (`pages.EndsAtOnce`).

**What it does not do.** The new row rises from below its place and not from the control that queued the task, which the lists of the projects do (`Rows`). The row fades in, which
makes a layer as large as the row for some 14 frames; a test keeps it to 24 layers in the first 30 frames of a row that comes and none after
(`TestARowQueuedAfterTheListWasShownRisesIntoItsPlaceAndFadesIn`); the dock makes none as it comes and goes, as the desktop draws no transition.

**The budgets** of [awake on touch](#awake-on-touch) hold, each by a test, in a window of 1280 by 800 dp on the software renderer: the frame of eight running tasks costs
3.7 to 3.9 ms at the median and 5.6 to 6.2 ms at the 95th percentile (budgets: 8 and 16), against 3.1 to 3.5 and 3.9 to 6.3 ms for the loading indicator and the wavy bar that
they replace, which is 1.1 to 1.2 times at the median (1.25 to 1.4 times, 5.8 and 11 ms against 4.6 and 8.1, on a busier machine), under the 2.5 that is allowed
(`TestTheFramesOfThePartsAreWithinTheBudgets`). The code of the parts allocates nothing of its own in a frame: the paths, the stops of the gradients and the numbers are made once, and
the objects of a frame are those that the toolkit allocates to paint a path or a gradient (`TestThePartsOfATaskAllocateNothingOfTheirOwnInAFrame`). The parts keep no image
(they draw paths and fills), so there is none to free at rest, and the frames after the tail are none (`TestThePartsOfATaskThatDoesNotRunMoveAtTheirEntranceAndRestAfterTheTail`,
`TestAPageOfEndedTasksRestsAfterItsEntranceAndTheTail`). No word was added to any screen: the census is untouched.

Each part, row and dock has a test that steps the clock a frame at a time and reads the frames, not the end: on the desktop (`mygo/ui/pages/taskparts_test.go`,
`taskrow_test.go`, `taskdock_test.go` and `taskdockcounts_test.go`, and `mygo/ui/tasks_motion_test.go`) and in the phone app (`mygo/phone/screens/tasks_motion_test.go`) the row that comes
rises, scales and fades by the numbers above, goes past its place by no more than its spring does and is in it with no frame asked for; the mark rings its check with two rings and
rests, and shakes once on a failure and rests; the stages fill in turn; the wave swells with the progress and lies flat at its end; the parts of a row are awake at their entrance, while the pointer is over the
row and while the task runs, rest after the tail, stop while the window is hidden, and stand still with less motion; what shows how far a task has come stays for the afterglow and folds
away; the dock grows, keeps its height as the task ends, folds its wave where the task fails, and the snack bar above it glides down with it; and the count of the dock rolls over at least 6 frames, to what the line says
once `kit.RollDuration` has passed, and stands at the new number at once with less motion. In the web interface (`task-motion.test.ts`, `task-draw.test.ts`, `task-parts.test.ts`, `tasks.test.ts`, `dock.test.ts`, `dock-count.test.ts` and
`tasks-style.test.ts`) the same is read on a fake clock, with the drawing recorded as a list of calls (`task-recorder.ts`); `tasks-style.test.ts` applies the two expressions of the gateway's test of the built page
(`TestThePageMovesOnItsSprings`) to `tasks.css`, so that a sheet that gives a transition or an animation a duration or a curve of its own fails where it is written. The cameras that draw the frames to PNG, which is how the motion is looked at, are `mygo/ui/tasks_capture_test.go` and
`mygo/phone/screens/tasks_capture_test.go` (`TASKS_OUT=dir go test ./ui -run TestCaptureTheTasks`, `TestCaptureTheTaskEnds` and `TestCaptureTheDockEnds`, and `TestCaptureThePhone…` in
`./phone/screens`; they write nothing and skip without `TASKS_OUT`, and `TASKS_DARK=1` draws the dark theme).

### The projects

The lists of the [projects](ui-spec.md#projects) are made of the primitives above and add no spring of their own. The desktop and the phone app draw their rows and their tiles with one set of
parts (`mygo/ui/pages/living.go`: `Rows`, `Tile` and `DropPlaces`, which `mygo/ui/projects.go`, `groups.go` and `projects_motion.go` and `mygo/phone/screens/projects.go` and `projects_dialogs.go` use);
the web interface does the same in `mygo/web/src/project-motion.ts`, which `projects.ts`, `groups.ts` and `project-actions.ts` call. The numbers that are plain constants (`TileLeanScale`,
`TilePressScale`, `TilePressTurn`, `ShakeReach`, `ShakeTurn`, `ShakeStep`, `ShakeKicks`, `DropScale`, `DropRise`) are in `living.go` and in `project-motion.ts`, one to a line, and a test reads the second from the
first to the digit (`TestTheNumbersOfTheMotionOfTheProjectsAreTheWebInterfaces`). The tile is the rounded square with the letters of a project, which tells projects apart.

| What happens | What moves | Spring |
| --- | --- | --- |
| The list is shown | The rows come in one after the other, the first eight (`StaggerMax`), 30 ms apart (`StaggerStep`): each rises 12 dp (`StaggerRise`) into its place. On the desktop and in the phone app it only moves and does not fade, because a fade draws a row into 14 layers (measured); it is a pose where a GPU draws the window, and where the processor does the row is laid out where it rises from (`kit.MoveBy`), as a pose is painted point by point over all of it, which made the frames in which the rows came in cost several times what they do. The web interface fades them as well, which costs it nothing. The rows after the eighth, and every row where less motion is asked for, are in their places from the start | default spatial (the rise), default effects (web: the fade) |
| The pointer, a finger or the keyboard comes to a row | The tile of the project breathes by the clock of its region (`kit.Breath`) and leans out of its row as a card that is picked up does (`kit.Lifting`): it rises `LiftRise` (2 dp), grows by `TileLeanScale` (4 %) and its shadow grows, for as long as the touch lasts and for the tail after | fast spatial (the lean) |
| A row is pressed | The tile sinks to `TilePressScale` (0.92) and turns by `TilePressTurn` (12°), the pose of a pressed group of buttons (`kit.GroupPressed`), and goes back as the press ends | fast spatial |
| A project misses tools | Its tile shakes once as its row is first shown, after the row has settled: five kicks, each a new target of the spring, `ShakeStep` (70 ms) apart, that pull it to one side, to the other and back by `ShakeKicks` (1, −0.8, 0.5, −0.25, 0) times `ShakeReach` (4 dp) and `ShakeTurn` (6°), a little less each time. A project that begins to miss tools while its row is shown shakes too, and one that goes on missing them does not shake again | fast spatial |
| A project is added | Its row drops from the button that added it: it sets off at `DropScale` (0.6) of its size with its middle on the middle of the button, goes to its place, a little past it, and settles, while the room that it takes opens and the rows after it make room. A row that no button added (the project that *Undo* puts back, one that another device added) rises `DropRise` (12 dp) from below | default spatial (the flight and the room), default effects (web: the fade) |
| A project is removed | Its row collapses out, and the rows after it follow the room that closes; the snack bar with *Undo* comes in under the page | default spatial |
| The ready projects are folded or unfolded (desktop) | The room that the row of *N ready* folds opens and closes, its rows coming in one after the other as it opens | default spatial |
| A group is shown, a member joins or leaves it, a version is set (desktop and web) | The lists of the groups, of the members of a group and of the versions that it holds are rows of the same kind: they come in, grow, drop and collapse as above, and a member that joins drops from the button that opened the menu that added it. On the web the rows that the change puts in other places glide to them (`flip` of `motion.ts`) | default spatial |
| The version of a tool changes | Only the digits that change roll, and the others stay: `rolled` (the `count` of `motion.ts`) on the web, and in the desktop application and the phone app the version in the title of the row rolls beside the plugin (`rollingTitle` of `pages/tools.go`, `kit.RollText`), where the version and the plugin are short tokens that each fit a line of their own (`rolls`); elsewhere the title is the plain one. Assistive technology reads the whole title once | the counter's |

**Awake.** The tiles are awake on touch ([above](#awake-on-touch)): for the entrance as their row is shown (`AvatarEntrance`, 0.6 s), for a moment as the pointer comes onto the row, a finger is put on it or the keyboard comes within
it (in the web interface also at each movement of the pointer over it), and for the tail after a touch: 2 s on the desktop, 3 s in the phone app and 8 s in the web interface; the entrance has no tail after it, and a pointer that stays does not hold the tiles awake: they rest after the tail and ask for no frame with the pointer still over the row. The shake is an event of its own that begins when the row has settled and is over before the entrance burst of 1.4 s ends. When the entrance or the tail is over the tiles draw no frame, set no timer
and ask for no tick; a window that is hidden or has lost the focus stops them at once, and with less motion nothing moves and every row is as it ends. Every tile has its own clock and its own springs, and
the phase of its breath is ahead of the clock by what its name makes it, so that tiles side by side are not in step.

**What it does not do.** The pointer wakes a tile as it comes onto a row and not again as it moves over it, on the desktop and in the phone app: the engine gives a movement of the pointer to the innermost element that follows it, which in a row is the control that the pointer is on and not the row, while it gives a hover to every element on the way, so that the coming is heard and the moving is not; and a scroll
wakes none there that is at rest. In the web interface each movement wakes the tile, and a scroll wakes the tiles that are awake. The tile at the head of the details (the desktop's pane, `pages.Tile`; the phone's header, `pages.TileTail`; the
web's `headTile`) is alive by itself, as the tiles of the rows are: it is awake for its entrance and as the pointer comes onto it or moves over it, leans out while the pointer is over it, and rests once the tail of its
platform is over; it is not pressed and does not shake. The web interface forgets what its lists drew each time that its route changes (`forgetRows`), and a project that is added is opened and one that is removed leaves its page, so the page's own lists draw both
as no change (the row neither arrives nor folds away); `installProjects` sees the rows as they are made in the document instead: a row that comes to the list of the projects when it held others arrives, and one that goes from
it while it keeps others folds away (a copy of the row, which the style sheet folds as it folds the rows that leave a list that remembers them).
The style sheet also clips a row to the room that it grows into (`.nclip`), which would show a row that flies from a button as a strip that grows; `dropRow` lifts the clip for as long as the flight lasts.

**The budgets** of [awake on touch](#awake-on-touch) hold, each by a test. On the desktop, in a window of 1280 by 800 dp on the software renderer, with ten projects, the fold of the ready ones open and the pointer going to
another row in each frame: a frame costs 4.6 to 5.5 ms at the median and 5.8 to 7.6 ms at the 95th percentile (budgets: 8 and 16), against 3.2 to 3.5 and 4.6 to 5.4 before the tiles were alive, which is 1.4 to 1.7 times at the
median, under the 2.5 that is allowed (`TestTheFramesOfTheProjectsAreWithinTheBudgetsWhileTheirTilesAreAwake`); the frames of the page as it is shown cost 4.7 to 6.0 and 13.1 to 15.4 ms, the 95th percentile being the
first frame's layout of the whole page, which was 14.8 to 16.3 ms before (`TestTheFramesOfTheProjectsAreWithinTheBudgetsAsThePageIsShown`, which tries up to five times where the processor was busy). In the phone app
(360 by 800 dp, ten projects) a finger that goes over the rows at six a second costs 2.7 to 3.6 ms and 3.7 to 5.5 ms against 1.15 to 1.2 and 1.9 to 2.0 before, a finger that is on another row in each frame 3.9 to 4.7 and 5 to 6.5
against 1.2 and 1.7 to 2.1, and the rows as they come in 4.2 to 5.3 and 8 to 9.7 against 1.5 to 1.9 and 7.8 to 10.4: the absolute budgets hold, and the **ratio does not hold at 2.5**: 2.2 to 3.9 times, which the tests
allow up to 4.5, 6 and 3 times what a frame of the same tab with its tiles asleep costs (the motion of the window reduced), the frames of the two windows drawn one after
the other so that whatever else the machine does falls on both (2.6 to 3.3, 3.6 to 4.4 and 1.3 to 1.9 times, under a load of 13 on 16 threads; the budgets, 8 and 16 ms, are those of the machine that they were
set on, whose frame of the sleeping tab costs 1.2 ms, and are stretched, 3 times at the most, for a machine whose frame of it costs more: a runner of CI, a machine that is busy), for a reason that is written where the ratios are (`projects_budget_test.go`): a frame of the toolkit costs 0.1 ms with the tiles awake, and the rest is the software renderer's, which puts a tile
that is turned and swelled and the soft shadow under it on the picture pixel by pixel, where it puts one that is not as a span of colour (with the pose taken away a frame costs 1.6 ms, with the shadows taken away 2.2 ms, as it is
2.8 ms, over the 0.9 ms of a window at rest); the real renderer paints what changed on the graphics processor and pays none of it. The code of the tiles allocates nothing of its own in a frame: an awake tile allocates, per frame,
what the toolkit takes for the gradient of its light (2), and a window at rest allocates nothing (`TestAnAwakeTileOfAProjectAllocatesNothingPerFrameOfItsOwn`, `TestTheTilesOfTheProjectsLeaveNothingAtRest`). The tiles
keep no image: they are paths and fills, so there is none to free. After the page is shown the window asks for its frames for the entrance of 0.6 s, which has no tail after it (it asked for about 2.4 s on the desktop and 3.4 s in the phone app, the entrance and the tail of a touch, until the unload of the pages of files made that too long: [memory](memory.md#the-home-page-at-the-reading-point)), and for none after (`TestTheTilesOfTheProjectsAskForFramesForTheEntranceAndTheTailOnly`). No word was added to any screen: the census is untouched.

Each motion has a test that steps the clock a frame at a time and reads the frames, not the end: on the desktop (`mygo/ui/pages/living_test.go`, `mygo/ui/projects_motion_test.go`) and in the phone app
(`mygo/phone/screens/projects_motion_test.go`) the rows rise one after the other by the numbers above, are in their places with less motion, and make no layer; a row that is added drops from the button that
added it and settles, and one that is removed collapses out with the rows after it following; the tile leans while the row is touched and rests after the tail, turns while it is pressed, wakes at the keyboard, stops while
the window is hidden and goes on where it was; the tile of a project that misses tools shakes once by the kicks and rests, and shakes again as a project comes to miss tools; the fold of the ready projects opens and closes
on a spring and makes no layer. In the web interface (`project-motion.test.ts`, with `projects.test.ts`, `groups-fold.test.ts` and `project-remove.test.ts`) the same is read on a fake clock, with fake nodes and a
fake screen: the shake and the drop are Web Animations whose keyframes are the spring itself (`spring-frames.ts`), and the tests read them by the numbers; the rows that come and go are told to the observer of the page as it would tell them. The
frames of the motion were looked at, as PNG, on the desktop (`mygo/ui`: the Go harness of the tests), in the phone app (`mygo/phone/screens`) and in the web interface (Chrome, with the Web Animations paused and set to each frame
in turn), in the light and the dark theme (the desktop in a tinted one too), at 1280 by 800 dp (the desktop and the web interface) and at 360 by 800 dp (the phone app and the web interface).

### The plugins in motion

The pages of the plugins (the list, the page of a plugin with its versions and its options, the versions to download, the registry) and the
dialog of the plan are made of the primitives above and add no spring of their own. The desktop and the phone app take their parts from
`mygo/ui/pages/toolchain_motion.go` (`Arrival`, `Slide`, `Stamp`, `Wipe`) and `mygo/ui/pages/dialog_steps.go` (`StepRoom`, `Crossfade`), and
the web interface takes the same from `mygo/web/src/toolchain-motion.ts` and `plan-motion.ts`: the numbers are the same (a test of
`mygo/ui/pages` reads the web module and fails where one differs), and a client moves only what it has. A touch sets each off, and each is
awake only while it moves ([awake on touch](#awake-on-touch)): once it ends no timer, no `requestAnimationFrame` and no tick is left. The
longest is the eighth row of a list, 210 ms of delay and 339 ms of the default spatial spring after the page shows it on the desktop and the phone (487 ms on the web), and the fill of a button
followed by the progress (267 and 487 ms) is about as long: none is awake 0.8 s after the touch, well inside the 1.4 s of an entrance and the tails
of a touch (2 s on the desktop, 3 s on the phone, 8 s on the web), and the tests find the window asking for no frame once it is over. Where the
system asks for less motion nothing moves, and every state is in its place at once.

| What moves | How | Spring | Where |
| --- | --- | --- | --- |
| The plugins of the list, the versions to download, the cards of the registry | The first 8 rows of a list that is listed rise 12 dp into their places one after another, 30 ms apart, as they are made, and do not fade; each holds where it starts until its turn. A row that is made more than 200 ms after the first of its list (`pages.ArrivalWindow`), as one that is scrolled to is, and every row after the eighth, is in its place at once. The cards of the registry are as wide as the page and three rows high: where the processor draws the desktop's window (`Env.Software`) they are in their places at once, as the groups of the settings are, and where a GPU draws it, and on the phone, they rise | default spatial | all three; the web interface plays the rise of `enter` (`motion.ts`) once for each row (`riseIn`) |
| The versions and the options | The rows of the tab that the person chose come in from the side that the tab is on, 24 dp from their places (`pages.SideFrom`): the options, which are after the versions, from the end, and the versions, which are before them, from the start; the first 8, 30 ms apart. The versions of a plugin that is opened come from the end, where its page comes from. The tab that goes does not go at once: on the desktop and in the phone app it collapses out of its room, drawn as it was and clipped to what is left of it (`kit.CollapseRoom`), as the tab that comes grows in (desktop) or rises into the room under it (phone); on the web the first 8 rows that were on the screen leave to the other side at the same turns as those that come, as a copy over the box that the tab had, which takes no input and is not read (`tab-motion.ts`). Where more than 12 versions are installed, the desktop makes each a row of the list of the details, which makes only the rows near what shows. As the tab changes to the options, the rows in view collapse in the same way: they stay above the options while they leave, what is left of them all clipped from the bottom, and then they go (`detail_leave.go`). No row is made for it, the rows out of view go at once, and it draws no layer. A person who comes back to the versions before the rows have gone sees them grow back from what is left of them, on the same spring, above the options, which collapse under them. Where the options were left scrolled down past where the rows start, the rows would be above the view as that place comes back, and they do not collapse. On the desktop a tab comes back to the place where the person left it (`detail_place.go`): while its room grows the list is asked for that place in each frame, a wheel, a key or a press takes it from the restore, and no frame is asked for once it is there; a list of more than 12 versions comes back to the version that was at its top, and as far into it, which is asked for once | default spatial (the slide), default effects (the fade, on the web) | all three |
| The mark of the version in use | The *Global* tag and the check that a version has as it becomes the global one are stamped on: they start at half of their size (`pages.StampFrom`) and transparent, settle at their size on the fast spatial spring, which goes a little past it, and fade in on the fast effects spring. A mark that the page is made with is in its place | fast spatial, fast effects | all three. On the web the page marks a version as global as its task is queued, so it goes on showing the version that was global until the fill below has crossed (`heldGlobal`), and the stamp plays once the fill is gone |
| The button that uses a version | It is *Use* on the desktop and *Use globally* on the phone and the web. The button is filled across as it is pressed: a pill of the primary colour, with a check in `on-primary`, is shown from the start of the button to its end by a clip whose leading edge is 20 dp round (`pages.WipeEdge`), in the 267 ms that the spring takes to settle. The row swaps the button for the progress once the fill has crossed (`Wipe.Holding`; `isFilling` on the web), so that the fill is the last that the button shows. The clip does not overshoot: a clip that went past the button would show nothing more | default effects | all three |
| An installation | The wavy progress that takes the place of the button comes in from the end, and the check that the row ends in, where the version is listed as installed within 5 s of the end of its work (`pages.CheckWindow`), is stamped on where the progress was. A version that is listed as installed at another time (the page opened, another device) gets no check | default spatial, fast spatial, fast effects | all three |
| The menu of *Add version* | It opens from the arrow of the split button and closes into it, as every menu of the kit does ([surfaces](#surfaces)): on the desktop and the phone the tests keep it under the arrow, ending where the arrow ends, and the web's menu grows from the arrow and starts where it starts | the menu's own | all three |
| The size of the dialog of the plan | A dialog is as wide as what it holds, so the field of the plan (680 dp on the desktop) and its preview (340 dp) were two widths, and the dialog jumped from one to the other. The room that holds the steps (`pages.StepRoom`) takes the width that the dialog has as the step changes and goes on to the width that the new step needs, on the default spatial spring; the view is cut at its sides while the room moves, and the text of a step that is wider than the room goes on lines as it grows. A dialog that narrows does not go below the width of the new step, as the spring would have it by a few dp: the lines of the preview fit it by as little, and went on two lines for 9 frames and back to one before this (`TestTheLinesOfThePreviewStayOnTheirLinesAsTheDialogNarrowsToIt`); one that widens does not go past the widest that a step may be. The web interface has a sheet of a width of its own, and goes in height: an observer has the height go from that of the step that went to that of the step that came, within 100 ms of the change (`STEP_FRAME`), with the content cut at its edge | default spatial | width on the desktop and the phone (432 to 325 dp in the phone's window of the tests), height on the web |
| The buttons of the plan | *Back*, *Preview* and *Apply* cross-fade as the step changes, where they swapped at once: the buttons of the step that goes lose their room and fade out while those of the step that comes take theirs and fade in (`pages.Crossfade`: the room, the pose and the opacity on one spring), so that *Cancel*, which stays, does not jump. On the web a copy of the row of the step that went lies over the new one and fades out while the buttons of the new row fade in; the copy takes no input and assistive technology does not see it (`crossfade` of `plan-motion.ts`) | default spatial (the desktop and the phone), default effects (the web) | all three |

**What it costs.** A row rises or slides without a fade, since the fade of an entrance is a layer as large as what fades, for as long as it
fades ([memory](memory.md#the-plugins-and-the-memory)): it moves by its pose, which has the processor paint the row again where it is and
draws no layer, and the fill is a clip at the time of the paint, which draws none either (the tests count the layers of every page and find
none). The marks that fade are small, and the buttons of the plan fade in layers of their own, none after they have faded. On the desktop, in
a window of 1280 × 800 dp that the processor draws, a frame of these pages costs 3.3 to 5.3 ms at the median as the rows come in (3.0 to 4.7
where they do not) and 2.8 to 4.0 ms at rest. At the 95th percentile it costs 7.8 to 23.3 ms (3.5 to 22.2 without the rows): the frames that
are over the 16 ms are those in which the shell moves the whole page in, which cost what they cost without the rows (1.04 to 1.05 times). On
the phone, in a window of 480 × 900 dp, it costs 3.7 to 6.1 ms at the median (1.5 to 4.3 without) and 5.1 to 17.1 ms at the 95th percentile
(5.1 to 14.4); the registry and the versions to download go over the 16 ms in a few frames, by up to 1.1 ms, which is 1.1 to 1.4 times what the same
frames cost without the rows. The tests (`TestTheFramesOfThePagesOfThePluginsAreWithinTheBudgets`,
`TestTheFramesOfThePagesOfThePluginsOfThePhoneAreWithinTheBudgets`) hold the median to 8 ms and the 95th percentile to 16 ms, or to 2.5 times
what the same frames cost without the rows, the best of five tries since a frame that waited for a core is not a frame of the page. A window at
rest draws no frame and allocates nothing; in the frames in which the rows move, the lines of the code of the motion allocate nothing:
the tests ask the profile of the runtime where each object of those frames was allocated, and none is in `toolchain_motion.go` or
`dialog_steps.go` (`TestTheMotionOfThePagesOfThePluginsAllocatesNothingOfItsOwnInAFrame` and its phone and plan counterparts; a line that
allocates makes them fail, as it was tried). What a frame allocates is the toolkit's: 11 to 136 objects on the desktop, the same with the rows
and without them, and, on the phone, up to 12 more with them, which is the toolkit painting again what a row holds, inside the page that the
router slides in (an avatar hashes its name and fills its shape each time it is painted). The clip of the fill allocates nothing at any place of
its spring (`TestTheClipOfAFillAllocatesNothing`).

**What is not done.** The progress of a version does not turn into its check: the progress comes in, and the check is stamped where it was, since a
morph needs the kit to keep the wavy progress until the check has taken its place (the end of the row of a tool of a project turns into the
next, [the tasks and the dock](#the-tasks-and-the-dock)). A row after the eighth, and one that is scrolled to, are in their places at once, as
the rows of a virtual list are made when they are scrolled to. On the web the buttons of the plan are drawn inside the body of the step, so the
cross-fade is made by an observer of the sheet with a copy of the old row.

The frames of every motion were looked at, as PNG, on the desktop (the Go harness of the tests), in the phone app and in the web interface (Chrome,
with the Web Animations frozen at each moment), in the light and the dark theme (the desktop in a tinted one too), at 1280 by 800 dp (the desktop and
the web interface) and at 360 by 800 dp (the phone app and the web interface), as strips of the same moments with and without less motion.

### The system, the navigation and the palette in motion

The page of the [SDKs of the system](ui-spec.md#sdks-of-the-system), the page of the [notices](ui-spec.md#notices), the badge and the icons of the navigation, the results of
the command palette, a pull on a tab of the phone app, a setting that changed and the numbers that change while a page is watched are made of the primitives above and
add no spring of their own. The desktop and the phone app take their parts from `mygo/ui/pages/toolchain_motion.go` (`Arrival`, and its `Rise` for a row of a list),
`mygo/ui/kit` (`counted.go`, `rise.go`, `pulse.go`, `nav_motion.go`, `counter_cap.go`); the web interface takes the same from `page-motion.ts`,
`nav-motion.ts`, `palette-motion.ts`, `settings-motion.ts` and `motion.ts`, on the same numbers (tests of `mygo/ui/kit` read the web modules and fail where one differs). Each is
awake only while it moves ([awake on touch](#awake-on-touch)); where the system asks for less motion nothing moves, and every state is in its place at once.

| What moves | How | Spring |
| --- | --- | --- |
| The blocks of the page of the SDKs of the system | The error, the line that says the scan is on, the group of what can be linked with its filter, each SDK that the page found, the suggestions and the groups of what failed, is not supported or was left out come in one after another as the page is shown: the first 8 rise 12 dp into their places, 30 ms apart, and do not fade. A block is as large as a card of the registry, so where the processor draws the window the desktop has them in their places at once (`Arrival{Heavy: true}`, as the cards are), and they move where a graphics processor draws it; the phone has the page in small rows and moves them in both. A SDK that the page lists after it was shown (the look of a plugin that ends later) is in its place at once. On the web interface the heads of the groups, the notes under them and the rows of the groups that are open have the turns, in the order of the page, and a group that is folded has none (`page-motion.ts`) | default spatial |
| The badge of a destination | It pops in from nothing and out to nothing: the pill scales on the fast spatial spring, which goes a little past its size, and the digits do not scale (a text under a scale makes a font for each 1/8 of an octave); they come in as the pill is half way. The number rolls as it changes (`kit.CounterCapped`, which says `999+` above 999). It does not pop as the bar is first shown | fast spatial |
| The icon of the destination that opens | It starts at 0.7 of its size (`kit.NavBounceFrom`) and settles in its size, going a little past it, as the destination is selected: on the rail of the desktop, on the bar of the phone and on the bar and the rail of the web interface. It does not bounce as the bar is first shown | fast spatial |
| The results of the palette | As the palette opens and as its results change, the first 8 rows that are made rise 12 dp into their places and fade in, 30 ms apart; the first of them wait 90 ms (`kit.PaletteResultsAfter`, `RESULTS_AFTER`) for the panel, which is still growing. A row that stays as the results change stays: the rows are kept by the command, the heading and the avatar that they are made of, where each update made them all anew | default spatial, default effects |
| A tab of the phone app that is pulled down | The four tabs (the overview, the projects, the toolchain, the settings) take a pull down at their top, also where what they hold fits the window (`refreshable`, `AlwaysBounce`), and read again what they show: the indicator spins for as long as that is read, for 600 ms at the least, and a pull while it is read asks for nothing. The window of a test has no overscroll to pull with, so the tests make the pull that a tab made (`pullsMade`) do what a pull far enough does | the indicator's own |
| A setting that changed | The whole row swells with its icon: to 1.02 of its size (`kit.PulseRowScale`; the icon to 1.12, `kit.PulseScale`), held for 120 ms (`kit.PulseHold`) and back, once, on the fast spatial spring. A row is as wide as the page, and 12 per cent of it would be tens of dp over the rows around it; 2 per cent is 3.6 dp at 360 dp. A change that comes while it pulses takes over from where it is, on the desktop and in the phone app (the web interface lets the pulse that runs finish). A row without an icon, as those of the configuration of the phone app are, swells as a whole alone | fast spatial |
| A number in a label | While a page is watched the number rolls where it can change, to the label's new text: what reads the page reads the whole label as one text, and a window that asks for less motion has it in its place at once. Which numbers roll is in the [table below](#the-numbers-that-roll) | fast spatial, fast effects |

**What it costs.** Every one is a pose, a scale or a number: none makes a layer (the tests count them). A window at rest draws no frame and allocates nothing. On the desktop,
in a window of 1280 × 800 dp that the processor draws, a frame of the page of the SDKs of the system costs 4.6 ms at the median with the blocks coming in, and 4.0 ms without
them; the page of the notices 5.3 and 5.0 ms. At the 95th percentile they cost 22.4 and 30.3 ms (21.3 and 27.3 without): the frames that are over the 16 ms are those in which the
shell moves the whole page in, which cost what they cost without the blocks (1.05 and 1.11 times). A frame in which a setting changes costs 4.0 to 4.6 ms at the median and 8.8
to 11.2 ms at the 95th percentile with the row swelling beside its icon (3.9 to 4.3 and 7.4 to 8.2 without the row). The tests hold the median to 8 ms and the 95th percentile to
16 ms, or to 2.5 times what the same frames cost without the motion (`TestTheFramesOfThePagesOfThePluginsAreWithinTheBudgets` has the two pages among its cases,
`TestTheFramesOfTheSettingsAreWithinTheBudgets` the pulse).

**What is not done.** The badge does not roll a number that is over 999 (it says `999+`). The sections of the settings after the eighth, a row after
the eighth of the notices and a block that a page adds after it was shown are in their places at once, as the rows of a virtual list are made
when they are scrolled to. The pull to refresh cannot be seen where there is no overscroll (Linux), and is held there by the state that it makes.

### The numbers that roll

A number in a label rolls when it can change while the label is watched, the label is a control, a heading, a tab, a chip, the title of a row or a line
of a page, and it is the one number that the label says apart from names that a person gave. A number of a thousand and more is written with the
separators of its groups in both languages (`1,234`) and rolls place by place with the separators staying. What reads the label reads it whole, as one
text (`Count`, `TitleCount`, `SubtitleCount` and `kit.Counted` in `mygo/ui/kit`; `countedText` of `count-text.ts` on the web). A label whose words hold the same
digits as its count twice over (`jdk21 (21)`) has no number that can be told apart from the others, so it is plain while it does. Nothing rolls a
progress (`Downloading 42%` of a task has a picture of its own), a time, a text inside a picture, a name that only assistive technology reads, a message
or a dialog, or a sentence that names a project or a version beside its count (`overviewMissing`, `projectGroupUsing`, `projectGroupUsed`). The digits
of a counter are all as wide (the tabular figures of the font, which `.countnum` of the web asks for too), so that nothing beside a number moves as it
rolls; text that does not roll keeps the figures of the font.

| The label | Desktop | Phone app | Web |
| --- | --- | --- | --- |
| The line of the dock that says how many other tasks run and wait | yes | yes | yes |
| How many more tasks wait, after those that are listed | yes | yes | yes |
| The titles of the groups of notices (new, read, resolved) | yes | yes | yes |
| The row of the overview that says that nothing is new while what was read still needs attention | yes | yes | yes |
| The button that lists every new notice (*Show all N new*) | yes | yes | yes |
| The title of the notice of the SDKs that vfox does not manage, and of the global versions that are not installed | yes | yes | yes |
| The button of the ignored findings | yes | yes | yes |
| The chip of a source of SDKs (*SDKMAN! 7*) | yes | yes | yes |
| The button that shows the sources that are folded away | yes | yes | yes |
| The button that links the SDKs that are picked, or all of them | yes (those picked) | yes | yes (those picked) |
| The button that shows more of a long list (*Show 20 more*) | – (the lists are virtual) | yes | yes |
| The button of the plan (*Plan (N)*) | yes | yes | yes |
| The tab of the versions of a plugin, and the heading where a plugin has no options | yes (the tab) | yes | yes (the tab) |
| How many versions there are to download | yes | yes | yes |
| How many versions a plugin has, in its row | – (the row says the version in use) | yes | yes |
| The fold of the projects that are ready (*N ready*) | yes | – | – |
| How many tools a project misses | yes (the chip of the tile) | yes (the line) | yes (the line) |
| How many tools a project's file names | – | yes | yes |
| The button that installs what a project misses | yes | yes | yes |
| How many projects a group has, under its name | yes | – | yes |

### Awake on touch

What a picture does by itself, which no press and no task asked for (the ripple of a lock, the drift of the stars of the orbit, the
water of the map, the spin of an avatar), is not a clock that runs for ever: it is **awake on touch**. A region is awake, which
is to say that it moves and asks for frames, while something touches it and for a *tail* after the last touch; then it rests in a
calm composition that looks finished, and asks for nothing: no timer, no `requestAnimationFrame`, no tick. A picture that moves
all the time keeps the window drawing 30 frames a second, and with them the processor, the memory that a frame leaves
([memory](memory.md#ambient-motion-and-the-memory)) and the fan, for something that nobody watches the whole time.

| Touch | What it is | How long it holds the region awake |
| --- | --- | --- |
| Entrance | the page that holds the region is shown | a burst of full energy and the quick release that ends it, 0.6 s by default and 1.4 s at the most, with no tail after it |
| Pointer | the pointer is over the region, moves over it or presses it; a finger that presses it | where the region shows what runs (a picture, the rows of the tasks, the water of the map), for as long as it is over it; everywhere else a moment at each event of the pointer, so that the region rests after its tail with the pointer still over it |
| Key | the keyboard comes to the region, or a key is pressed on it | a moment (200 ms) |
| Scroll | the wheel, or the fingers that scroll over the region | a moment |
| State | what the region shows changes: the event of a task, a notice, a version that is set; and while an installation runs | a moment, and for as long as the installation runs, which is the one thing that holds a region awake with nothing touching it |

A touch of a moment holds the energy at 1 for 200 ms (the *grace*), so that a pointer that moves does not make it sag between two
events. After the last touch the energy eases from 1 to 0 on a critically damped spring, which is the **tail**:

| Client | Tail | Why |
| --- | --- | --- |
| Desktop | 2 s | the pointer is a point that does not cover what it touches: the motion is seen as it goes |
| Phone app | 3 s | the finger covers the picture that it touches: the motion is seen once it is lifted |
| Web interface | 8 s | a tab beside other work, which is looked at in glances |

**The entrance has no tail of a touch.** A page that is shown is the page's doing and not a person's touch, and the window has a reason to stop drawing soon after it: the application unmaps the pages of its files two seconds after its first frame, and every frame after that faults about 13 MB of them back until the window rests, two seconds after its last frame ([memory](memory.md#the-home-page-at-the-reading-point)). The entrance is therefore a burst of full energy and, in its last quarter of a second (`kit.EntranceRelease`), a quick release to zero on a spring of its own, and the region rests as the entrance ends. A region says how long it lasts: `kit.EntranceDefault` (0.6 s: the calm mark and the parts of a task) where it says nothing, `kit.AvatarEntrance` (0.6 s) for the avatars and the tiles, and up to `kit.EntranceBurst` (1.4 s) for what moves by its age, as the water of the map does, and the parcels, the notes and the stars of the pictures of the modes. What touches a region while its burst goes on is the page arriving and joins the entrance: a pointer that rests where the window opened, which the toolkit reports as it comes, a key, a change of what the region shows (in the quick release too); it does not make the entrance longer (`TestATouchInTheBurstJoinsTheEntrance`). What touches it after that has the whole tail follow, as any touch does, from the end of the whole entrance where it came in the quick release (the entrance is held to its end, and a region that was touched has the time that it had before the release was quick) and from the touch where it came after (`TestATouchAfterTheBurstHasTheTailFollow`). A picture of a mode settles by itself after a touch, with the light that the pointer cast and the ring that a press sent out, which takes the tail of the clock: it names a short arrival (`AwakeSpec.Arrival`, `kit.EntranceArrival`, 250 ms), and only what touches it in its first frames joins the entrance; a touch after that has the tail follow the end of the entrance (`TestARegionThatNamesItsArrivalHasTheTailFollowATouchAfterIt`). A region that a touch made, as the tile that was at rest when the pointer came, has no entrance, and `EntranceRelease: -1` holds the full energy for the whole entrance and has the tail follow it, as every clock did before. The web interface has the same numbers (`awake.ts`, which `awake_web_test.go` holds to them).

The spring is set so that the energy is 0.01 (`AwakeRest`) one grace before the end of the tail, where it is 0 and the region
rests. A spring eases fast at first, so the eye sees the first 60 % or so of a tail: on the desktop the ripples are at 57 % of their
height 0.4 s after the pointer leaves, at 21 % after 0.8 s and at 6 % after 1.2 s, and flat by 1.8 s. The energy rises on the spring
of the fast effects, so that a region moves within a tenth of a second of a touch, and from where it was if it is touched in its
tail, with no jump. The water of the map has rested 1.4 s after the page is shown, and the window has drawn its last frame 1.7 s after at the
latest: the water flows in as the entrance of its clock, which has no tail, as it is the page's and not a touch of a person: the burst of full
energy lasts 1.15 s, and the last 250 ms let go of it on a quick spring (`kit.EntranceRelease`). What touches the map while the burst goes on, a pointer
that passes over it, a key, a change of what it shows, joins the entrance and does not make it longer (`TestWhatTouchesTheMapAsItAppearsJoinsItsEntrance`);
what touches it after, or holds on beyond it, has the whole tail follow (`TestTheMapKeepsItsFullTailAfterAPointerThatMovedOverIt`: a pointer
that rests over the map when the page is shown holds on beyond the burst, and holds the water for as long as it is there, as it always did), and
`TestTheMapDrawsNoFrameAfterItsEntranceEndsWhenNothingTouchesIt` counts the paintings of a map that nothing touches: the last comes at 1.4 s, and
at 1.15 s on the crowded one that rests as soon as its burst is over.

A picture takes two plain numbers from the clock, not the clock: an `energy` from 0 to 1 and a `phase` in seconds, which
advances at the pace of the energy, so that a region that has eased down stays where it came to. What moves by itself is
`sin(phase · rate) · amplitude · energy`, which at an energy of 0 is exactly the shape that was drawn: the surface of a lock is flat,
the stars of the orbit where they were laid and the water of the map still. The composition at rest is the same whatever touched the picture last
(a test draws it touched and untouched, and compares the frames). What the task moves, the parcel and its stage, runs on springs
that ask for the frames that they need; an installation that runs also holds its region awake, so that the ambient motion goes on
while the person waits for it, and the tail begins when it ends.

- **A window that is hidden, minimised or not the one in use stops the clocks at once**, and they go on from where they stopped when
  the window is back (`Context.WindowActive` and `WindowHidden` on the desktop and in the phone app; `visibilitychange`, `blur` and
  `focus` in the web interface, where a window is away only once it has lost the focus: a tab that was opened beside the one in use,
  and a browser that a check drives, never had it, and show their pictures all the same). A touch made while they are stopped (a task that
  ends in a window that is hidden) lasts from the time that the window is back, as long as a touch does, whatever the length of the pause
  (`TestATouchInAPauseLastsFromTheTimeThatTheWindowIsBack`, and its twin in `awake.test.ts`). The age of an entrance does not count the time that the clock was stopped, either (a stop shifts the time of the first frame as it does the others): a window that loses the focus in the middle of the entrance of the map comes back where its water was, and not at the end of the reveal (`TestThePauseIsNotCountedInTheAgeOfTheEntrance`, and its twin in `awake.test.ts`).
- **With less motion nothing moves** (`Theme.Still`, `prefers-reduced-motion`): the clock is never awake, no frame is asked for, and a
  state is shown as it is reached.
- **The map of every plugin on the processor of a computer** (a crowded map, whose frame takes 26 to 28 ms there) is awake only as it
  appears (for the 1.15 s of the burst of its entrance, and not the quick release that ends it) and while something installs, and rests at once where it is calm (`Awake.Rest`); the pointer neither lights it nor leans its
  islands there (see [Pictures](#pictures)).
- **The clocks are the same in the three clients**: `kit.Awake` (`mygo/ui/kit/awake.go`) on the desktop and in the phone app, and `Awake`
  (`mygo/web/src/awake.ts`) in the web interface, which a test holds to the numbers of the first (`awake_web_test.go`), as it holds the
  springs of the web interface to `kit.Expressive`. Both take the time as an argument, so the tests step them with a clock of their
  own; the web interface also has `AwakeLoop`, for a region that is no picture, which asks for `requestAnimationFrame` only while the
  clock is awake, and `touches` and `followWindow`, which have the pointer, the keyboard, the wheel and the window touch the clock.

**The budgets.** Each is kept by a test, in a window of 1280 by 800 dp on the software renderer (`mygo/ui/picture/budget_test.go`):

| Budget | Limit | Test |
| --- | --- | --- |
| The draw of a frame of a picture that is awake | 8 ms at the median (the map 10 ms) and 16 ms at the 95th percentile, which a frame of a display of 60 Hz has; the map of every plugin, which does not flow on the processor but as it appears and while something installs, 1/24 s | `TestTheFramesOfThePicturesAreWithinTheBudgets` |
| The allocations of a frame | no more than the picture made before the clock (the clock makes none), and none at rest | `TestTheFramesOfAnAwakePictureAllocateNoMoreThanTheyDid`, `TestAPictureAtRestAllocatesNothing`, `TestTheClockAllocatesNothing` |
| The frames after the tail | none: no draw, and none asked for, and the same with less motion | `TestEveryPictureMovesAsItAppearsAndThenRests`, `TestWhatEndsByItselfEndsWithinTheTail`, `TestAPictureThatMovesLessAsksForNoFrames` |

A frame is measured as the time of the draw of the picture plus what the software renderer takes to paint the window above an
empty window, with the pointer over the picture so that it is awake; a measure tries up to three times, as the tests of a
repository run side by side. The budgets are those of the machine that they were set on, a processor of 2023 with nothing else running
on it, where the empty window takes 2.2 ms and the work of the shapes (the curves of a shape turned and swollen 30 000 times, the least of
five tries, which a load of 12 hardly moves; `mygo/internal/testsupport/frametime` does it, with the arithmetic of `kit.BreathPath` written
out, so that the code that it measures the machine for does not move it) 5.6 ms. A machine that takes longer at either is slower at what a
picture asks of it, and is held to the budgets stretched by as much, 3 times at the most (`Machine.Stretch` of the same package, whose
`Measure` measures the machine for `budget_test.go` and the other tests of the frames), so that a runner of CI and a machine
that other work keeps busy are held to what the pictures cost them and not to what they cost a faster one. Both are measured because the
empty window is the painting of the renderer, memory more than anything, and says little of the code that a picture draws with: a runner
of CI paints it 1.2 to 1.5 times slower than the machine of the budgets and draws the pictures 1.6 to 2 times slower (a frame of the map
cost 12.4 ms there with the empty window at 3.3 ms, which gave a budget of 12.0 ms, and 12.6 ms with it at 2.6 ms, which gave 9.5 ms).
Both are logged with the budgets that they give. The map costs 6.2 to 6.9 ms in the light theme and 7.8 ms in the dark on the machine of the
budgets, 97 % of the 8 ms in the dark, so that a machine on which it is a thirtieth slower than the work of the shapes says goes over: its
budget at the median is 10 ms (the 95th percentile is the others').
The unit tests of CI count the coverage, and the counters slow down the code of the pictures, which they count, and not the work that
the machine is measured with, which they do not, so that the budgets cannot stretch for them: the tests that hold a frame to a time skip
under the counters and under the race detector (`frametime.Skip`), and `shared/scripts/test-mygo.sh` runs them a third time without either, one package
after another (`TestTheTestsThatHoldAFrameToATimeRunWithoutTheCoverage` fails when one is missing from its list, or does not skip first). The tests of the
pages of the desktop and of the screens of the phone that hold a frame to the same 8 and 16 ms are held the same way, and stretch for the machine as the
pictures do, by the empty window and the work of the shapes that each test measures in each of its attempts (the best of them where it keeps the best
of its attempts), up to three times; the tests that stretched by a rule of their own keep it, and none stretches for the speed by more: the overview of the desktop by
how much more than 5 ms a frame of the page at rest costs (it was not capped before), and the projects tab of the phone by what a frame of the same tab with
its tiles asleep costs. The frames in which a page is drawn for the first time or a dialog opens cost more on fewer processors, which neither
measure of the machine sees: on the runners of CI the 95th percentile of the page of the projects as it is shown is 7 to 9 ms with 4 processors,
8 to 9 with 2 and 14 to 15 with 1, and that of the notes of a release opening 9 to 13, 11 to 14 and 16 to 20 ms, against the 16 ms of their
budgets. The application
keeps the Go scheduler to four processors (`limitProcessors` of `main.go`), so the budgets are held with four (`ProcessorsReference`, which
`TestTheProcessorsOfTheBudgetsAreThoseThatTheApplicationIsKeptTo` keeps equal to that cap): a test that times frames keeps its process to
four at the most while it runs, so that a runner with more does not time them faster than the application draws them, and on fewer the
budgets stretch by how many times fewer the process has, as they do by the speed of the machine: 4/3 with three and 2 with two. That covers
what the frames cost on two (up to 1.2 times as much as on four). With one processor (`MinProcessors`) the tests skip and say why:
painting, the collector and the goroutines of the program take turns on it, a frame costs 1.6 to 1.9 times what it does on four, and a budget
stretched that far would hold nothing. The stretch for the speed is held to three times and the one for the processors is not, and the two
multiply, to six times at the most for a test that runs. The tests that stretch by a rule of their own (the overview of the desktop, the projects
tab and the pages of the plugins of the phone) stretch for the processors in the same way, their budgets and their ratios to the frames that
they are drawn beside (`frametime.ProcessorsNow`).
With four processors the two frames sit at their budgets on the machine that the budgets were set on. A change that adds motion measures the frame before it does, and does not end above 2.5 times that
without a reason written down here. An image that a motion needs is kept only while the region is awake, 1 MB at the most; the
clock keeps none, and the pictures cache none of their own. The screen census is untouched: no motion adds a word to the interface.

The frames before and with the clock, at the median and at the 95th percentile, in milliseconds (light theme; the budget tests
print them with `-v`):

| Picture | Before | With the clock |
| --- | --- | --- |
| Conveyor | 1.86 / 2.86 | 4.9 / 6.0 (see below) |
| Orbit | 0.58 / 1.48 | 3.8 / 5.6 (see below) |
| Loom | 1.40 / 3.49 | 3.1 / 4.3 (see below) |
| Locks | 0.40 / 1.39 | 2.6 / 5.7 (see below) |
| Rhythm | 0.28 / 1.69 | 3.4 / 5.1 (see below) |
| Map | 6.99 / 9.75 | 5.70 / 8.85 |
| Map of every plugin | 27.8 / 34.6 | 23.7 / 28.6 |

The numbers differ by what the pictures draw while they are awake (a ripple at its full height draws more than a flat surface), not
by the clock, which is a few numbers. In the web interface, in Chrome, the script of a frame of a picture takes 0.3 to 1.4 ms at the
median, before and with the clock alike, but for the conveyor, the locks, the loom and the orbit (below).

**The conveyor ends above 2.5 times** the frame that it had before its rework (2.5 to 2.6 times in the light theme, 2.9 to 3.2 in the
dark), for a reason written down here as this page asks. The scene that it replaced was a belt, four stations and a parcel with flat
shadows (1.9 ms at the median and 3.6 ms at the 95th percentile in the light theme, 1.7 and 3.1 in the dark, the pointer over it); the
rework is a room with depth and light, which costs 4.8 to 5.0 ms at the median and 5.6 to 7.0 ms at the 95th percentile in the light
theme, and 5.0 to 5.4 and 5.9 to 7.1 ms in the dark (`TestTheFramesOfThePicturesAreWithinTheBudgets`, and the least of seven medians in
four more runs, on a machine whose load was 2 to 4; under a load of 8 the median reaches 6 to 7 ms and under a load of 10 or more 8 to
10 ms, which is the machine's, and the map goes over its budget there as well): two thirds of the 8 ms of the budget at the median, and
about two fifths of the 16 ms at the 95th percentile. The second round of the rework dressed the room of a wide window and left the
frame within 0.3 ms of where the first had it (4.7 ms and 5.5 to 6.4 ms in the light theme). The lamps that hang over it, each with a
glow, are about 1.0 ms of it when drawn alone, the hatch with the crates 0.4 ms, and the tape, the rail, the steam, the flash and the
beacon less than the noise of that measure (0.4 ms); a narrow window draws none of the room. What paid for them is the edge of the belt
that catches the light: it was one bar that slants across the whole belt, which the software renderer paints over every pixel of the box
that holds a turned bar (900 by 150 px at 1280 dp wide), and it took 1.6 ms of the frame; it is drawn in pieces of 56 dp now, each of
which holds little more than it covers, and takes 0.2 to 0.4 ms. (A face as thin as a line took none, but it is a path on a computer
and a sheared rectangle on a phone, which antialias a strip of 1.3 px differently, and `TestThePicturesWithoutMasksLookAsThoseWithPaths`
saw it.) What the rework adds as a whole is what it is for: a soft contact shadow under everything that stands on the floor, a beam of
light with motes in it, a gloss on the faces of every material, gears that turn a tooth at a time, a helper that watches the parcel, and
29 kinds of small detail, each on a beat of its own. About a fifth of the processor time of the measure is the blur of the large soft
shadows (the software renderer's `shadow`); the small ones are nested pills, one fill each. A frame allocates at most 429 objects (425 in nineteen of
twenty runs), under the ceiling of 490 (`TestTheFramesOfAnAwakePictureAllocateNoMoreThanTheyDid`), and nothing is drawn, allocated or kept at rest: the
conveyor keeps no image of its own, what stays a mask is capped (36 units for the tile of a plugin, 40 dp for a sign, 0.85 units for the
helper), and nothing that changes its size from frame to frame is a mask at all (a transform scales it, as the atlas would keep a mask
for each size), so that a phone holds 1.0 to 1.1 MB more than an empty window for it ([memory](memory.md#motion-and-memory)).

In Chrome (headless, with the software raster; the conveyor before its rework measured the same way, in brackets; the least of four runs
of each state, on a machine whose load was 2 to 6) the script of a frame takes 2.5 to 2.7 ms at the median and 3.4 to 3.6 ms at the 95th
percentile at 1280 × 300 dp (1.2 to 1.3 and 1.6 to 2.2), 2.4 to 2.6 and 3.1 to 3.3 ms at twice the density (1.3 and 1.9 to 2.3), and 1.9 to
2.0 and 2.5 to 2.8 ms at 360 dp wide at twice the density (1.2 to 1.3 and 1.9 to 2.1): 1.5 to 2.3 times the script that it had (the first
round of the rework took 1.9 to 2.1, 1.7 to 2.0 and 2.0 to 2.4 ms at the median). With the canvas flushed, which has the raster of the
browser do its work, a frame takes 8.6 to 9.5 ms at the median (9.8 to 12.4 ms at the 95th percentile) at 1280 dp wide (3.0 to 3.2 and
3.7 to 4.4), 17 to 19 ms (19 to 21 ms) at twice the density (5.0 to 5.1 and 6.0 to 6.2), and 7.7 to 8.8 ms (9.1 to 10.0 ms) at 360 dp wide
at twice the density (3.2 to 3.8 and 4.1 to 4.7): 2.0 to 3.7 times what it took, for the same reason. A single run, with the machine busy,
took up to 3.2 ms of script and 12 ms flushed at the median at 1280 dp wide, and 22 ms at twice the density. The shadows of the canvas
are not most of it (without their blur a frame flushes in 8.9 ms, as with it, and in 17.3 ms at twice the density); the rest is the number
of fills and gradients of a room, which a browser with a GPU for its canvases would draw faster, and none was measured. The picture draws what goes on by itself at 30 frames a second
(90 in 3 s while an installation runs) and none at rest or with less motion, and the finished picture is the same, pixel for pixel,
before and after it was touched and pressed, and as the picture that is shown with less motion (0 of 384,000 pixels apart at 1280 dp
wide, in the light and the dark theme, in four states).

**The locks end above 2.5 times** the frame that they had before their rework, which is the reason that this page asks for: 2.3 times the
median and 2.6 times the 95th percentile of the frame with the clock of the scene that they replace (1.14 / 2.21 ms), and 6.4 and 4.1 times
those of the frame before the clock (0.40 / 1.39 ms). That scene told the installation in about 860 flat shapes; this one tells the migration
in a landscape that is worth looking at, about 2,300 flat shapes in a frame at 1280 dp wide: walls of stone in courses with ladders, moss and
drips, three rows of crests and the shafts of light on every body of water, the towers, gates, culverts and lamps, the boats with their wakes
and reflections, and twenty-five kinds of small detail, each of which a test leaves out alone to see the picture change. A frame costs 1.8 to
2.7 ms at the median and 4.0 to 6.3 ms at the 95th percentile at 1280 × 800 dp on the software renderer, in the light and the dark theme, with
the pointer over it or playing in it (`TestTheLocksPlayedWithStayWithinTheBudgets`): about a third of the 8 ms of the budget and of the
16 ms. A frame allocates at most 42 objects, the ceiling is 135, and nothing is drawn, allocated or kept at rest, no image included. The web
interface draws the same shapes, about 2,300 of them (16,800 calls of the canvas) in a frame at 1280 × 300 dp and 1,200 (8,800) at 360 × 260,
and has not been timed in Chrome since the rework. The page at rest draws no frame, and the finished picture is the same, pixel for pixel,
before and after it was touched and pressed.

**The loom ends above 2.5 times** the frame that it had before the work on the clock, for a reason written down here as this page asks. The
loom that it was then was a few rows of flat pills and a shuttle (0.84 to 0.94 ms at the median and 2.3 to 2.4 ms at the 95th percentile, the
pointer over it); it is now a cloth across the whole width of the picture, with depth and light: the weave of every stripe, the warp that runs
through it, its folds and its sheen, the shaft of the lamp and the lint in it, the loose warp in bundles with the weights tied to it, the
patterns of the cloth that was woven before, and what a success or a failure throws. It costs 2.8 to 4.3 ms at the median and 3.7 to 7.2 ms at
the 95th percentile in the light theme, and 2.8 to 5.1 ms and 4.1 to 8.4 ms in the dark one, the pointer over it
(`TestTheFramesOfThePicturesAreWithinTheBudgets`, eight runs under a load of 2.3 to 4, with the empty window at 2.7 to 3.3 ms): about as much as
the loom of the first rework took in the same session, before this one was written (3.6 and 7.8 ms in the light theme, in one run; the table gave
it 2.3 and 3.6 ms, measured on a quieter machine), and under the 8 ms and 16 ms of the budget. Every fill is upright, because a fill that is turned costs
44 µs against 0.3 µs for one that is not, and no gradient is a large one; only the weights, the shuttle and the pieces of the celebration are
paths, which are made once and kept, and the texts are laid out once and their widths kept. A frame allocates 62 objects in the scene of the
budget test and 78 at the most in any state of the loom (the ceiling is 90,
`TestTheFramesOfTheLoomAllocateNoMoreThanItsCeilingInAnyState`); the frames in which it throws its celebration allocate 120, one more for
each of the 64 pieces, which the toolkit makes to fill a path (870 when each piece made a path of its own in every frame). Nothing is
drawn, allocated or kept at rest, no image included: the loom has none, and what it remembers is a struct of about 8 KB. In Chrome (headless, with its
software rasterizer; four runs under a load of 1 to 2) the script of a frame takes 3.2 to 3.8 ms at the median and 4.2 to 4.8 ms at the 95th
percentile at 1280 × 300 dp, 4.0 to 4.5 and 5.1 to 5.7 ms at 1280 × 800, 3.3 to 3.6 and 4.2 to 4.6 ms for a picture of one task, and 1.9 to 2.1 and
2.8 to 3.0 ms at 360 × 300; under a load of 4 to 7 the medians went up to 5.4 ms and the 95th percentile to 8.3 ms, within the 16 ms of a frame of
60 Hz in every run. The loom of the first rework was not timed in Chrome again before it was replaced, so no ratio is given for the web interface.
With the canvas flushed, which asks the rasterizer for the pixels, a frame at 1280 × 800 takes 8.8 to 9.9 ms at the median and 10.1 to 13.4 ms at
the 95th percentile, the time of that rasterizer. The page at rest draws no frame, and the finished picture is the same before and after it was
touched and pressed.

**The map with its life** costs about a millisecond more. Measured with and without it in the same runs, in the light and the dark theme, a frame
of the map takes 6.2 to 6.9 ms at the median and 8.1 to 11.4 ms at the 95th percentile, against 5.6 to 6.8 and 6.9 to 10.3 without it; a frame of the
map of every plugin takes 25 to 27 ms and 29 to 36 ms, against 24.5 to 25.6 and 28.3 to 40 (its budget is 1/24 s, 41.7 ms). The machine that
measures them is shared: other runs of the map went from 5.8 to 7.5 ms at the median, and to 16 ms at the 95th percentile once. That is 1.2 times at the
median at the most, under the 2.5 that is allowed; in a window of 1000 by 420 dp it takes 9.2 and 12.8 ms at 1x and 2x with the life against 9.3 and
14.1 without, which the noise of the machine hides. The life is drawn as upright discs and rectangles, which cost the software renderer little, and
the islands that breathe are one path of a fixed place, so that a frame makes no mask. The soft shade of the clouds (seven radial gradients for each of
the two shadows and the patch of light) cost 0.1 to 0.3 ms more for the map than the stadiums that they were drawn with before, and 1.4 to 1.8 ms for the map of
every plugin, which is why that one has none on the processor, where it is calm (`TestACalmMapHasNoCloudsOverItsLand`). Measured one after the other in the
same process, nine rounds each, the least of the medians: 6.08 to 6.35 ms in the light theme and 7.77 to 7.87 ms in the dark one for the map (1.04 and 1.01
times), and for the map of every plugin 26.2 and 25.8 ms without clouds against 27.5 and 27.5 ms with them (1.05 and 1.07 times), under the 8 ms and the
41.7 ms of their budgets. The machine is shared, and its load was from 5 to 11 for most of the round, which raises these numbers and cannot lower them: the
budget test, run four times in a quiet quarter of an hour (a load of 2.4 to 3.4), found 6.8 to 7.4 ms at the median and 7.8 to 11.7 ms at the 95th
percentile for the map (light and dark), and 26.0 to 28.5 ms and 32.4 to 39.7 ms for the map of every plugin, which draws no cloud, within the 8 and 16 ms
and the 41.7 ms; at a load of 5 to 9 the map of every plugin took 30 to 40 ms at the median and 37 to 50 ms at the 95th percentile, over its budget at times (the test
tries up to three times, and passes with the first try that is within its budgets). A frame allocates 800 objects at the most (1505 for the map of every plugin), under the 1130 (1895) that it took
before the clock: the hashes of the names that it took in every frame are kept now, and each gradient of the clouds takes two objects of the toolkit, 42
for a frame of the map, none for the crowded one. No image is kept at all, and the glyph atlas of a phone does not grow with the life: the pictures hold 2.5 to 3.0 MB over an empty window
there, under the 6 MB of `TestOnAPhoneThePicturesTakeNoLargeMasks`. In Chrome the script of a frame of the map takes 2.2 to 2.7 ms at the median and 3.9 to
7.6 ms at the 95th percentile, and the map that has come to rest asks for no frame in the 3 s after its tail (counted by `requestAnimationFrame`, for the
map and for the crowded one).

**The orbit stays within 2.5 times** the frame that it had before this rework, 2.1 ms at the median and 3.4 ms at the 95th percentile in the
light theme (5.25 ms is 2.5 times), and says here what it costs, as this page asks. The orbit that it replaced was a sky of a nebula, 32 stars,
74 specks of dust, the beads of a track and a ring of five stages. This one is the sky of a use ([the orbit](#the-orbit)): nineteen kinds of detail, with
nine clouds of light in two planes, 46 stars at three depths, three rings of dust and three beaded rings of the sky with a moon on each, a ring of
96 beads with the other versions on it, a track and up to four tasks that wait and three that ended, the bead of the task with its light and its
route, the seat with its halo and its corona, the scope, and what happens once as a version comes in. A frame takes 3.0 to 4.1 ms at the median and 3.8 to
5.9 ms at the 95th percentile in each of the seven states that its own test measures, in the light and the dark theme (1.4 to 2.0 times; on a busy
machine it has reached 4.9 ms and 7.8 ms, 2.3 times), with the pointer over the picture and the picture at full energy
(`TestTheOrbitFrameCostsWhatTheDocsSay`, which holds them to the 8 and 16 ms of the budgets); the frame of the budget test is 3.8 / 5.6 ms in the
light theme and 3.5 / 4.6 ms in the dark. The draw of the code of the orbit takes 0.14 to 0.27 ms of it; the rest is what the software renderer takes
to paint what is drawn, which it paints by its area: a radial gradient costs about 21 ns a pixel (0.03 ms for a light the size of a bead and 0.5 ms for
one 160 dp across), a flat disc about 5 ns, a shadow as much as a gradient and a path filled under a transform 0.13 to 0.3 ms. So the lights are as wide
as the eye sees them and no wider, the stars, the dust and the beads are flat discs, and the few shapes that move (the bead of the task, the seat, the
moons, the initials) are filled at the origin, at one size, and moved by a transform, which takes no mask of the atlas wherever they are. A frame allocates
at most 106 objects (100 at the median, and 73 while a version that came in rests) where the ceiling of the budget test is 140 (it was 210 for the orbit
that this one replaced), which are the painter's (a gradient takes two) and those of the name and the avatars that every mode draws, as before; nothing
that the orbit makes itself is allocated in a frame: the stops, the dashes and the routes are written into room that the picture keeps (`orbitSky`).
Nothing is drawn, allocated or kept at rest, and no image is kept. The script of a frame in Chrome has not been measured for this orbit: the web
interface makes the same calls of the canvas, about 2,500 to 5,000 in a frame.

**The rhythm ends above 2.5 times** the frame that it had before its first rework, 0.27 ms at the median in the light theme and 0.48 ms in the
dark (0.7 and 1.2 ms are 2.5 times), and within 2.5 times the frame that it had before its second, for the reasons written down here as this
page asks. Before the first it was five lanes, a line and the notes that fall (0.3 to 0.5 ms at the median and 0.9 to 1.6 ms at the 95th
percentile, the pointer over it); the first rework made it a hall of some hundreds of shapes (2.4 to 3.6 ms and 3.3 to 6.1 ms in the light
theme, 2.7 to 2.9 and 3.8 to 4.5 ms in the dark), and the second, the stage of the removal of a version, is a hall of as many shapes and other
ones: 90 bars with a cap, a lit top and a reflection each, nine lamps with the three cones of light that each throws and the pool that each makes,
a truss and a row of footlights with a small light every 10 and 15 dp, two stacks of speakers, the lane that plays with its lamp, its two ladders
of lights and its four pads, up to six short lanes with theirs, the motes, the notes of the groove, the conductor with its ring and its baton. A
frame takes 2.8 to 4.4 ms at the median and 3.8 to 7.8 ms at the 95th percentile in the light theme, and 2.5 to 4.6 and 4.4 to 7.4 ms in the
dark (the machine that measures it is shared, and runs differ by as much), at 1280 × 300 dp with the pointer over the picture and the picture
awake: at most 1.5 times the frame that it replaces at the median, and under the 8 ms of the budget at the median and the 16 ms at the 95th
percentile in every state of a removal (it runs, succeeded, failed, was cancelled, waits, and at rest in each), with a press and without one, and
as each ends (`TestTheFramesOfTheRhythmAreWithinTheBudgetsInEveryStateAndAtEveryEvent`). The beams are not turned: each cone is a stack of upright
slices of 6 dp, and the one shape that is turned is the conductor, whose mask is 64 dp at the most, so that the frame stays where the software
renderer of a computer without a GPU keeps it. A frame allocates at most 30 objects where it allocated 74 (the ceiling is 40, where it was 80;
`TestTheFramesOfTheRhythmAllocateNoMoreThanTheCeilingInEveryStateAndAtEveryEvent`): the hits, the notes of the groove and the path of the shapes
are written into room that the memory of the picture keeps, and so are the styles of its texts and the vector icons of its stories, which the
picture makes once and does not make again; the answer of each spring to a blow is a formula and not a spring that steps. Nothing is drawn,
allocated or kept at rest, no image included (the rhythm has none, and what it remembers is a struct of a few KB with that room). The web
interface draws the same stage in 7.9 to 8.8 thousand calls and settings of the canvas for a frame at 1280 × 300 dp, where the picture that
it replaces drew 4.3 to 5.5 thousand (1.6 to 1.9 times, and `rhythm-draw.test.ts` holds it under 9.5 thousand): a beam is one piece of
gradient for each of its cones there, where the desktop stacks slices, which cost it less than a gradient does. The element itself, in Chrome,
asked for no frame and set no timer in 19 s at rest, asked for 30 frames a second for as long as the pointer was over it and for the 8 s after
it, and for none after that.

**In the end-to-end scenarios** a picture at rest is checked to ask for no frame, and one that is touched to ask for them, by counting
them. On the desktop and in the phone app, the build with the `e2e` tag has the description of a picture end with the number of
frames that it drew, `frames: 12` (`picture.FramesPrefix`; the build of the releases says nothing of the kind), and
`automation.Tree.Frames("activity")` reads it from the automation tree: the key matches as it is or before its first space, so
`activity` is the picture of the work of any function. A scenario reads the count, waits and reads it again (at rest the two are
equal), moves the pointer over the picture and reads it a third time (it has grown); the count reaches the description after its
frame, so while a picture still draws it lags by one, and at rest it is exact. In the web interface, `chrome.CountFrames(tab)` adds a
script that runs before the page does (`Page.addScriptToEvaluateOnNewDocument`) and wraps `requestAnimationFrame`, and
`chrome.FramesAsked(tab)` and `chrome.FramesRan(tab)` read how many frames were asked for and how many ran
(`shared/tooling/internal/chrome/framecount.go`). A page at rest asks for none. Do not count while a `Recorder` records, which asks
for frames of its own; timers are not counted.

The scenarios hold the pictures of the three clients to these counts. On the desktop, the sessions `motion` and `motion-reduced` of
`e2e-run fake` (`shared/tooling/internal/e2erun/motion.go`) take the picture of the installations and the map of what is in use on a
computer that has installed a version. The first starts with the motion set to Full and the second with it set to Reduced, so that neither
follows the desktop of the runner: the Windows Server of a runner has its animations off, the motion of System is Reduced there, and the pictures
stand still. They come to rest as the entrance of 1.4 s ends after the page is
shown (the check allows the 2 s of a tail more, for a computer that is busy), and draw no frame in the 3 s after that; they draw for as long as the pointer is over them (at least a sixth of their rate in
every second, which a computer that is busy still does) and draw their last frame within 2 s after it left; the keyboard on them and
the wheel over them (not the map, which the wheel turns) wake them for a tail. The rows of the toolchain have no count, and are
watched by whether the window asks for a frame (`idle` of the automation plugin, asked only where the window is at rest): they ask for
frames as the pointer comes to them and for none at rest. With the motion set to Reduced, in the settings and from the start, a touch
paints a frame or two and nothing asks for more. In the web interface, `web-check` does the same on the overview, in a tab of its own
with the tail of 8 s, and also hides the tab (`chrome.Hide`: it minimises its window), where no frame is asked for at all. The map of
the web interface has the tail where it is crowded too, as a frame of it costs a browser as little as that of another ([Pictures](#pictures)), and the
check holds it to the tail of the other pictures, with the pointer on its middle. Each check has a test on a model
of the client that keeps the policy and on models that break it in one place (a picture that never rests, one that the pointer does
not wake, one that it does not hold awake, one without a tail, one with a tail too long, one that asks for frames while hidden, one
that moves with less motion): `motion_test.go` in `e2erun`, and `awakecheck_test.go` in `chrome`.

**Adding motion to a picture** is taking the two numbers of the clock in its frame (`frame.energy` and `frame.phase` in
`mygo/ui/picture`, `ActivityFrame.energy` and `.phase` in the web interface), scaling what oscillates by the energy, and measuring the
frame before and with it (`measureDraw`). A motion that ends by itself, such as a burst of confetti, asks for the frames that it needs
through `Awake.Ask`, and for none where less motion is asked for.

### Surfaces

The generic components of the kit (`mygo/ui/kit`) have a life that the table of springs above does not list: dialogs and menus, switches,
chips, buttons, fields, snack bars, avatars, indicators, lists, and the focus ring and the ripple of everything that is pressed. The
phone app has no copy of them, since its dialogs and snack bars are the kit's, and the web interface draws the same in `surfaces.ts` and
`theme.css`, which call `overlay.ts`, `modal.ts` and `api.ts` ([below](#surfaces-on-the-web)). They keep to [awake on touch](#awake-on-touch): a component moves while it is touched (the pointer over it
or moving over it, a press, a key, a change of what it shows), for the tail after the last touch, and then rests as the finished
composition that was drawn, with no timer, no `requestAnimationFrame` and no tick. A window that is hidden or not in use stops them at
once, and with less motion nothing moves and each state is shown as it is reached. Every part has a spring of its own, none moves in
step with another, and nothing makes a layer: no transition of a page, no layer of the window, no image that is kept. The numbers that the
clients share are consts of `mygo/ui/kit/surfaces.go` and of `mygo/web/src/surfaces.ts` (`DialogFrom` is `DIALOG_FROM`), and
`surfaces_web_test.go` fails when they differ.

| Component | What it does | Spring |
| --- | --- | --- |
| Dialog | Grows from the control that opened it, as a container transform: a window on the dialog starts centred on the control, as large as the control is in the direction that it is the more of (0.1 of the size of the dialog at the least and 1 at the most, so that it never starts larger than it ends), and the dialog moves and the window grows to its place while the scrim fades in; as it closes the window shrinks back into the control. The words keep their size throughout, since nothing is scaled (see below). A dialog that no control opened (a timer, a task) opens a window of 0.8 of its size about its centre. The control is the one whose click is being handled (`Env.activate`), so a page names nothing | move and window as it comes: default spatial; window as it goes and fade: slow effects, so that the panel is whole before it has arrived |
| Menu | Unrolls as a window on it from where its box meets its anchor (the middle of what the two share along each axis, as Compose's `DropdownMenu` has it), from 0.6 of its size, and its entries come in one after another (the entrance of the [primitives](#the-primitives-of-motion): the first 8, and those after them with the 8th, since a menu is in view whole and none of it may show before the entry above it); the chevron of a split button or a dropdown turns over while its menu is open and back as it shuts | unroll: default spatial; window as it goes and fade: default effects; chevron: fast spatial, going past 180° by a few degrees |
| Switch | The thumb is 16 dp off, 24 dp on and 28 dp while pressed, when it stretches 8 dp toward the end that it will travel to and keeps the edge that it comes from; it casts a soft shadow that grows as the press lifts it, and has a light edge above; the track and the thumb change colour with its position, both ways, and do not jump; a check mark turns in from a quarter of a turn back and grows from 0.4 of its size as the thumb arrives | fast spatial |
| Button, chip | A button breathes while the pointer is over it, and so does a chip: it swells by 3 % at most (half of the breath, none of its turn). A chip that is turned on widens by its check mark, which is uncovered as the room that it takes grows (clipped to it, so the label glides to its place and never goes past it) | fast spatial; breath |
| Text field | The label floats between its two sizes; the outline of a field that has the focus is drawn from the middle out to both ends, and is 1.3 times as thick at its peak before it settles | fast spatial (outline, label), fast effects (colour) |
| Snack bar | Rises 64 dp to its place with a bounce, and its action pulses once, to 1.12 times its size, 200 ms after the bar has come and for 120 ms | fast spatial |
| Avatar | Breathes as it first appears (a burst of 600 ms, shorter than a picture's since a page has many), each by a phase of its own from its name, and while it is touched; at rest it is exactly the shape that was drawn | breath |
| Loading indicator, wavy progress | The amplitude of the wave eases in from flat, and the shape of a loading indicator grows from 0.4 of its size, as they come | default effects, default spatial |
| Lists, collapsible parts | A row collapses, grows and changes places on a spring, and `kit.Collapsible` opens and closes on the default spatial spring by the room that `kit.CollapseRoom` has an element take, in every theme (see above) | default spatial |

**Dialogs and menus open a window, and scale nothing.** The toolkit rasterizes text that a scale draws larger or smaller at the size that it
shows, and keeps a font for each size (`ui/rasterscale.go`, in steps of an eighth of an octave): the floating label that passed through 25 sizes
left 8 MB of C memory behind ([memory](memory.md#the-surfaces-and-the-memory)). A dialog that grew from a button, from 0.3 of its size, would
pass through 15 sizes of each of its texts and a menu from 0.6 through 6, where the scale from 0.8 of the version before passed through 3. So the
desktop and the phone move the panel (a pose of x and y, no scale) and clip it to a window of its box that follows how much of it shows: centred for a
dialog, kept at the pivot for a menu, with the corners of the panel's own radius (28 dp and 16 dp), reaching past the box by up to 24 dp as it nears
the whole, so that the shadow is not cut in a step at the end (the edge of a smaller window casts no shadow, the shadow being the box's, which the window clips:
it arrives with the box, and goes with the first frame of the going). The window as it comes is the binding of a style, which goes with the element when it goes,
so the exit has the window that the element goes back into in its own style, with a transition (`ClipInset`) on the spring of the fade, which the engine runs
(a transition on the way in would have each step of the window chase the next, and the window would trail the panel). The web interface, whose
compositor scales a layer that it rasterized once, scales the panel by the same numbers; the phone's tests, which draw with the processor, show the
fade only, where a GPU has the window grow.

**Every part that is pressed** (buttons, icon buttons, chips, list items, the destinations of the rails and the bars, switches, the entries
of menus) has the same life: a light under the pointer that follows it (a radial gradient), a ripple that spreads from where the pointer
was (from the middle where it was not over the part) in 12 % of the colour of the content, on the default spatial spring, and fades on the
default effects spring once the press is let go, and, for the keyboard, a ring that grows out from the edge, 3 dp wide and 2 dp
away, on the default spatial spring and with no overshoot. A destination of the navigation draws the light and the ripple inside its indicator (a disc of 32 dp for one that is not
selected, as it grows) and the ring around the whole indicator of 64 by 32 dp. The breath of a button or a chip is made at the first move of the pointer over it and not when it
is built, since it costs memory for each control, and a control has one live pose (mygo takes one for an element): a page that wants a pose
of its own on a button puts the button in an element that has it.

Each has a test that steps the clock a frame at a time (`surfaces_*_test.go` in `mygo/ui/kit`; `surfaces.test.ts` in the web interface):
that the part starts where it should, goes one way, goes past its end by no more than its spring does, is at its end once the spring has
settled with no frame asked for, is still where the window is hidden or not in use, and is in its place in the first frame where less
motion is asked for. A part that has an icon is measured by where the window shows the icon (`LocalToWindow`) and not by its pixels: the
picture of a test window leaves out the icons that the census is told of. The screens of the census are untouched, since no motion adds a
word to the interface, and the phone app, whose tests draw with the processor, shows a dialog that fades where a GPU has it grow: the grow
is held by the tests of the kit, which read the pixels outside the window (`TestTheWindowOfADialogCutsWhatIsOutsideItAsItComesAndAsItGoes`)
and check that nothing that a dialog or a menu holds is scaled (`TestADialogAndAMenuScaleNothingAsTheyGrow`).

**The budgets** are kept by `surfaces_budget_test.go`, in a window of 1280 by 800 dp that is full of controls (buttons, chips, switches,
avatars, fields and lists, with the wavy progress and the loading indicator) on the software renderer:

| Budget | Limit | Measured, before and after |
| --- | --- | --- |
| A frame while the controls move (`TestTheFramesOfTheSurfacesAreWithinTheBudgets`) | 8 ms at the median and 16 ms at the 95th percentile | 2.7 to 3.2 ms at the median and 3.3 to 5.0 ms at the 95th percentile before; 2.4 to 3.2 and 3.4 to 5.1 ms after (the part that is the toolkit's, layout and the display list, 0.04 to 0.18 ms at the median before and 0.05 to 0.19 ms after): no more than the noise of the renderer, since the software renderer paints what the toolkit asks for and the motions here ask for little |
| The allocations of a frame (`TestAnAwakeControlAllocatesNothingPerFrameOfItsOwn`) | none at rest; awake, no more than the toolkit takes for the gradient of the light under the pointer, which is 2 | 0 at rest, 2 awake |
| What an untouched control keeps (`TestAControlThatNothingTouchedKeepsNoBreath`) | 35 000 bytes for a button or a chip | 30 698 and 32 040 before, 31 259 and 32 625 after (+0.6 KB each; with the breath made when the control was built it was +4.3 KB) |
| An image that a motion keeps | 1 MB at the most, freed at rest | none: no surface draws an image that it keeps |
| The frames after the tail | none | none (the `surfaces_*_test.go` count them) |

The heap of a control in bytes, before and after (`runtime.MemStats` over 700 of each, the two taken one after the other on the same computer):
a label 9 361 and 9 350; a button 30 698 and 31 259; an icon button 17 519 and 17 568; a chip 32 040 and 32 625, and one that is on 36 460 and 41 069
(the room of its check mark has a motion of its own: +4.6 KB); a switch 21 138 and 24 513 (the pose of its check: +3.4 KB); an avatar 16 930 and
18 695 (+1.8 KB); a text field 43 353 and 45 480 (the sweep of its outline: +2.1 KB); a list item 35 893 and 36 029. A mix of 700 of them took
25 191 bytes a control and takes 27 025, which is 7 % more; no layer is drawn and no image is kept.

#### Surfaces on the web

The web interface draws the same surfaces with the same numbers (`mygo/web/src/surfaces.ts` and `theme.css`; `surfaces_web_test.go` of
`mygo/ui/kit` fails when a number of one differs from the other) and with the means that a page has. What plays once, a surface that
opens or closes, a snack bar, a ripple, is a Web Animation whose keyframes are the spring itself, sampled at every frame of 60 Hz from the
exact solution of `spring.ts`, so that the compositor draws it and no script runs while it plays. What follows the state of an element (the
chevron, the switch, the chip, the outline of a field, the ring) is a CSS transition on the `--sp-*` springs. What breathes while it is
touched (the buttons and chips that the pointer is over, the avatars) is driven by an `AwakeLoop`, which asks for a frame only while its
clock says that something moves: after the tail of 8 s there is no timer, no frame and no inline style left. A hidden tab and a window that
lost the focus stop it at once, and where less motion is asked for (the system's, or the setting of the page) nothing plays and each state is
shown as it is reached. Only Chrome was looked at.

- **Dialogs, sheets and confirmations** are a container transform. A click that the page captures notes the control that was pressed (a
  button, a link, `role=button` or `menuitem`, a `summary`, `[data-container]`; the cover button of a row counts as the row) with its box;
  the handler that opens takes it once, within 250 ms, so that what a timer or an answer opens has none. The panel is moved and scaled
  about its centre: from the middle of the control, at the larger of the control's width and height as a share of the panel's (0.1 to 1: a
  control wider than the panel gives 1, from its middle), or from 0.8 of its size where there is no control; a sheet at the foot of a phone
  grows from its foot. Move and scale are on the default spatial spring. The panel, and its backdrop (`.scrim::before`, a layer of its own, so
  that the backdrop does not fade the panel with it), fade on the slow effects spring, to exactly 1 at its own settle time. The closing plays on a copy of the element
  (class `leaving`, `aria-hidden` and `inert`, what was typed kept, the ripples left out), put after the element so that the identifiers
  stay: it takes over from the pose and the speed that the opening had reached, goes into the control where it is now, or back to where it
  came from where the control is gone, and is taken away when its animations end. The desktop moves the panel and opens a window on it, as the
  toolkit would raster its text again at each size that a scale passes; the web scales a layer that the compositor made once, about the same
  origin and by the same numbers.
- **Menus** grow from `pivot` of `surfaces.ts`, which is the `pivot` of the desktop: on each axis the end of the menu that faces the
  anchor where the anchor is wholly beyond it, its start where the anchor is wholly before it, and else the middle of what they share. They
  grow from 0.6 of their size on the default spatial spring, with no move, while they fade in on the default effects spring, so that a menu is
  whole before its scale has settled. The entries come in one after another (`enter` of `motion.ts`): the first 8, 12 px up while they fade in,
  30 ms apart (210 ms for the 8th and for every one after it: a menu of ten has the delays 0, 30, … 210, 210, 210 ms), so that no entry shows before the one above
  it. Where no box of the anchor is known the menu grows from the corner at its start, or at its end
  where it is aligned with the anchor. The closing is a copy of the whole menu (its entries are not staggered) that shrinks into the same point and fades on the default effects spring, taking over
  from an opening that is still under way. A dialog that an entry of a menu opens grows from the box that the entry had when it was clicked.
  The chevron of a control with `aria-haspopup=menu` turns over by CSS while `aria-expanded` is true, on the fast spatial spring, past 180° by
  about 17° before it settles, and turns back as the menu shuts, however it was shut.
- **Switches.** The thumb is a circle of 24 px, shown at 16 px off, 24 px on and 28 px while it is pressed (`SWITCH_THUMB_OFF`, `SWITCH_THUMB_ON`,
  `SWITCH_THUMB_PRESSED`); while it is pressed it is 8 px longer toward the end that it will travel to and keeps the edge that it comes from. It casts a
  soft shadow that goes from `0 1px 2px` to `0 2px 4px` under the press, and has a light edge on its top. The check travels with the thumb and
  morphs as the thumb arrives: it grows from 0.4 of its size, turns in from a quarter turn back, and fades in, with the give of the spring. The thumb
  moves on the fast spatial spring and the colours of the track and the thumb change on the fast effects spring (the desktop mixes them by the
  position of the thumb).
- **Buttons and chips.** Every kind (button, group, split button, chip, icon button, segment) morphs its corners on the press and on the release, on
  the fast spatial spring: a pressed button of a split pinches its outer corners to 8 px. A `Crowd` holds one clock for each control that was touched and
  one loop, made when the first is touched: the pointer over a control (not a touch), a key, or `:focus-visible` wakes it. The scale is
  1 + `HOVER_BREATH` × (breath − 1), at most about 3 % and no turn, from a phase that comes from a hash of the class and the text, so that neighbours
  are out of step. A control that nothing touched has nothing; after the tail the style is taken off, the clock dropped and the loop stops asking
  for frames. The check mark of a chip widens the chip by its room, clipped, so that the label glides.
- **Ripples.** A press makes a `<span class="ripple">` in the control (buttons, icon buttons, chips, segments, the entries of menus, the items of
  lists, the items of the command palette, and the destinations of the navigation on their pill), from where it was pressed, or from the middle for a key.
  A circle in the colour of the content, `RIPPLE_ALPHA` (12 %) of it, spreads to the farthest corner on the default spatial spring, clipped by the shape of the
  control. On the release it fades on the default effects spring while it goes on spreading, and is taken away. One at a time on a control, none where
  less motion is asked for, and two animations for a press.
- **The light under the pointer** is a soft round spot in the colour of the content (`currentColor`) over the state layer, on the controls that ripple: a mouse or a
  pen over one lights it, a touch does not (the ripple answers a touch). A list row is lit as one, across its avatar too (the page draws the avatar above the cover button
  of the row, and a light that went out and in as the pointer crossed it would flicker), and a destination of the navigation on its pill. It is a radial gradient of `GLOW_RADIUS` (120 px)
  that falls linearly from the centre to nothing, clipped by the shape of the control, centred on the pointer, which is kept in the box of the control. Its alpha at the pointer is
  `min(GLOW_STRENGTH × layer, 0.3)`, where `GLOW_STRENGTH` is 1.2 and the layer is the opacity of the state layer under it: 9.6 % over a control (the layer is 8 %) and 12 % under a press
  (10 %; the web draws no layer of its own under a press, so its 12 % is the light alone). It fades on the fast effects spring, from where it is and at the speed that it has, so that
  coming, going, coming back and pressing never jump. A move writes two custom properties, `--lx` and `--ly`, and only when the pixel changes, in one passive delegated
  `pointermove` listener: it asks for no frame and starts no timer, and at rest nothing runs. The element (`span.glow`, `aria-hidden`, no pointer events) is made by the first move
  over the control and taken away once the pointer has left and it has faded. None where less motion is asked for (a light that is lit goes out at once), and none where the colours are
  forced (`display: none`). Not ported: the desktop keeps its light at the last place of the pointer while a key has the focus; the web has no light for the keyboard.
- **The ring of the keyboard** is 3 px wide and 2 px away, as on the desktop, and grows from none on the rise of the default spatial spring, stopped where the spring first
  reaches its target (214 ms in): a browser draws an outline in whole pixels and rounds them down, so that a ring that went past would go from 3 px to 2 px and back. Its colour is
  `min(1.6 × grown, 1)`, whole by 95 ms. One variable, `--ring`, holds the three transitions, with the curves `--ring-rise` and `--ring-show` (`linear()`, which a test recomputes from
  the spring; a browser without it keeps the default effects curve), and each control that has transitions of its own ends its list with it. On the blur the ring leaves along the same curve
  (the desktop hides it at once). A field draws no ring around it, its outline is the ring; rows and the dock draw it inside.
- **Text fields.** The label lies in the empty field at 7/6 of its size and floats to its place above it on the focus, or when there is text: only the two sizes, on the fast spatial spring, its
  colour on the fast effects spring. `surfaces.ts` gives a field that has no placeholder one of a space, so that CSS can tell an empty field from one that has text, and the placeholder that a field
  has shows once the label has floated. The outline is the border of 1 px and an inset shadow that grows to 1 px more on the fast spatial spring (it passes 1.0475, under `OUTLINE_OVERSHOOT`, 1.3), the
  border going to the primary colour on the fast effects spring: nothing around the field moves, and there is no second ring. The desktop draws the outline from the middle out to both ends.
- **Snack bars.** A snack bar rises `SNACK_RISE` (64 px) on the fast spatial spring, so that it bounces, while it fades in on the fast effects spring; its action pulses once, from 200 ms after the bar has
  come: from 1 to 1.12, held for 120 ms, and then the spring is let go from where it is and at the speed that it has, so that it swings back, a little under 1, and settles (one animation). A bar that is
  closed leaves as a copy that sinks 64 px and fades on the fast effects spring (183 ms, no bounce).
- **Avatars** share one clock: an entrance of 600 ms, a tail of 8 s, woken by the pointer over one, a wheel or a key, and only those in view breathe. The scale and the turn are the CSS properties `scale` and
  `rotate`, not `transform`, which the spin of the hover has, and the letter turns against it and stays upright. At rest each is exactly the shape that was drawn: no inline style is left, and the loop is
  disconnected.
- **Loading indicators and wavy bars.** The shape of an indicator grows from `LOADING_ENTRANCE` (0.4) of its size on the default spatial spring (the CSS `scale`, so that the morph and the turn that go on
  for ever are not touched), and the wave of a bar swells from flat on the default effects spring (the `d` of its path, which equals the markup at its end). Where less motion is asked for both are at their size at
  once and what goes on for ever stands still: in a duration of 0.01 ms it would turn at each frame of the screen and keep the page awake.
- **Collapsibles and rows.** `.fold` opens and closes on the default spatial spring by the room that its content takes, clipped to it, and the rows after it follow; a row that arrives grows from nothing and one
  that goes folds away.
- **Depth.** The shadows of the scale of elevation are variables (`--elev-1` to `--elev-3`: a sharp shadow under the edge and a soft one around it, as `kit.Elevation` casts them), with a rim of light on the top
  edge (`--rim`, 10 % white in the dark theme, where a shadow does not show; `--rim-inverse` for the snack bar). Dialogs and the command palette have the third and a rim, menus the second and a rim, snack bars the
  third and the inverse rim.

What the web does not have as the desktop does, and why: it scales the panel of a dialog or a menu where the desktop opens a window (above); it draws the ring in whole pixels, 1, 2 and then 3, and leaves it along the same curve on
the blur; the outline of a field grows as a ring and does not run from the middle out; the colours of a switch run on a time of their own; the wave of a bar swells as one path, where the desktop flattens it near 0 and 1; the
snack bar sinks 64 px where the desktop's goes down by the spring that it came on. None of the animations of the page is a transition of a page or a layer of the window.

### The motion of the frame

The frame of the web interface is what stays while its pages change: the rail and the bar of navigation, the command palette, the switcher
of environments and, in the settings, the connections and the devices. It moves on touch as the pictures and the surfaces do ([awake on
touch](#awake-on-touch)): it moves while it is touched and for the tail of 8 s after the last touch, and then it rests as the finished
composition, with no timer, no `requestAnimationFrame` and no tick. Every motion of it is on the springs of the table above, and none is
linear. What plays once is a Web Animation whose keyframes are the spring itself, one for every frame of 60 Hz from the exact solution of
`spring.ts` (`spring-frames.ts`; the last keyframe is exactly the end, so that nothing snaps when it is over), and no script runs while it
plays. A motion that is sent elsewhere goes on from where each part of it is drawn and at the speed that it has, and never jumps. Where less
motion is asked for (`prefers-reduced-motion`, or *Reduced* in the settings of the page) each part is in its place at once and no animation
is made at all. No motion adds a word to the interface. The phone app has a frame of its own, on the same springs ([the chrome of the phone
app](#the-chrome-of-the-phone-app)).

| Part | What moves | Springs | Code |
| --- | --- | --- | --- |
| The pill of the selected destination (rail and bar) | One element behind the destinations flies from the old destination to the new, on its edges and not by a scale, so that its corners stay round: the edge that leads goes on the fast spatial spring and the edge that follows on the default one, so that the pill stretches on the way and draws together as it arrives, and a shadow (4 px, 20 %) lifts it off the rail while it is drawn out. A pill that is sent elsewhere on its way goes on from where each of its edges is, at the speed that it has. A destination that is pressed pinches the corners of its pill to 8 px. Where the colours are forced the element is hidden and the pill of the destination draws `Highlight` | fast and default spatial | `rail-motion.ts` |
| The rail that opens and closes | Its width goes on the default spatial spring and each part of it goes from where it was drawn to where it is, on transforms: the label of a destination slides from under its pill to its side and becomes the larger of its two sizes. Opening, a label goes across on the fast spring and then rises to its line on the default one; closing, it drops to its line first and then goes across, so that no label passes through the icon that it leaves. What only the open rail has (the name of the product, the arrows of the switcher) comes in from 16 px to the left, 60 ms after the rail sets off, and fades in; the icon of the menu button turns in from 90° at 0.6 of its size | default and fast spatial, default and fast effects | `rail-motion.ts`, `icon-motion.ts` |
| The page that comes | The first 8 elements of the page that are on the screen (its heads, its search, the rows of its lists, the parts of its details) enter one after the other, 30 ms apart, each on a spring of its own: along the axis of the change for a step forward (28 px from the end) or back (from the start), and rising as the entrance of the [primitives](#the-primitives-of-motion) does for a destination, or for the details beside a list, which are what changes in a wide window. The page itself only fades in, and the one that goes slides 16 px the other way as it fades out, so that its elements move and the whole page does not. On a phone the title of the page rises as the destination changes | default spatial, default effects | `page-motion.ts`, `theme.css` |
| The rail, awake | The mark of the product breathes, and turns up to 5° and moves up to 2.5 px toward the pointer; the icons of the destinations lean up to 3 px toward a pointer that is within 96 px of them, each on a spring of its own. The pointer, a key, the wheel and a change of destination wake it, and so does its entrance of 1.4 s | fast spatial | `rail-life.ts` |
| The command palette | It grows from the search button that opened it as a container transform, and goes back into it (opened by the keys, it comes 24 px from above at 0.96 of its size). Its results enter one after the other from 90 ms after the panel sets off, and one that was listed before stays where it is. The words that were typed are marked in the titles, from the first place that starts a word of the title (else the first that holds them), and the mark grows in from its start as a highlighter does. The height of the panel follows what it lists | default spatial, slow effects (the panel and its backdrop), default effects | `palette-motion.ts` |
| The environments | The tile of the switcher turns in (40°, from 0.5 of its size) as the tile of the environment that was chosen, and the lists slide in along the line of the switcher: forward to an environment that comes later in it, back to one that comes earlier. The rows of the picker enter one after the other, and the tile of the switcher rises 2 px under the pointer | fast and default spatial, default effects | `env-motion.ts`, `environments.ts` |
| The connections and the devices | The code of a pairing link scales in from 0.6 of its size, turned 8°, and a band of light passes over it 160 ms after it has landed. The group *Paired devices* enters row by row, and the row of a device that has just paired is lit by a wash behind its content, which fades | fast spatial, fast and slow effects | `arrivals.ts` |
| The end of a scroll | Where the wheel pushes the results of the palette, the rail or a menu past its end, what it holds goes on with the wheel as a rubber band (28 px at the most) and its rows are drawn apart: the row that is farthest from the edge moves the most, and the one at the edge 30 % of that. When the wheel has stopped for 90 ms it goes back on a spring that passes its place a little. Where the browser has an overscroll of its own (macOS, iOS and Android) this does nothing, and `overscroll-behavior: contain` is kept | default spatial | `stretch.ts` |

**What is awake, and what is not.** Only the rail has a clock (`rail-life.ts`, on the `AwakeLoop` of `awake.ts` with `touches` and
`followWindow`, as the surfaces have): an entrance of 1.4 s when the page is shown, which has no tail after it, and the tail of 8 s after a touch, at the end of which the mark and the icons are
where they rest and no style is left on them. A hidden page and a window that lost the focus stop it at once. Everything else plays once, as a Web
Animation, for what changed (a destination, a rail that opened, a page, a result, a code that loaded, a row that came), and nothing runs after it.
The one timer of the frame is that of the stretch, which sees the wheel stop (90 ms) and ends with the spring that follows. Each of these comes
from `initChrome` (`chrome.ts`), `palette.ts` and `environments.ts`; the pages that the settings draw are watched by `arrivals.ts` and not edited, so that a
code that loads and a row that is added are what play.

**Kept to the springs.** Every spring is one of `SPRINGS`, and every declaration of the style sheet takes its time and its curve from `var(--sp-*)`,
which the test of `mygo/gateway` holds (its expressions, replayed on the build of the page, found no declaration with a duration or a curve of
its own). Two motions animate a layout property, which the rule of [the refresh rate](#refresh-rate) otherwise leaves to the fold of a row: the pill, which flies on
`left`, `top`, `width` and `height` of one small element, since a scale would have its corners scaled with it, and the height of the palette as it
follows its list. No script runs while they play, and the style and the layout of the one element are what they cost.

Each motion has a test that steps a fake clock and a fake page (`spring-frames.test.ts`, `rail-motion.test.ts`, `page-motion.test.ts`,
`rail-life.test.ts`, `palette-motion.test.ts`, `arrivals.test.ts`, `env-motion.test.ts` and `stretch.test.ts`, with `motion-fake.ts`; no browser
and no `jsdom`): the part is where it should be in frames between its start and its end, goes one way and past its end by no more than its
spring does, and is at its end when the spring has settled with no animation left, no frame asked for and no timer; a motion that is sent
elsewhere goes on from where it was; and where less motion is asked for the part is in its place at once and nothing was made.

Measured in Chrome (headless, 1280 by 800, with the software raster, in the light theme; the page before this change in brackets): the page at
rest, 11.5 s after it was shown, asked for no frame, no timer and no interval in 4 s and had no animation of a script, as it did before. With the pointer over the rail,
frames came for as long as it moved, and for the 8 s after it, and none in the 3 s that followed. The display of the measure ran at 120 Hz, and the page counts twice
the frames that it did (98 against 56 in 20 moves of the pointer), as the rail has a loop of its own beside the one of the surfaces. A window that
had lost the focus asked for no frame while the pointer moved over it. Where less motion was asked for, in the setting of the page and in the
system's, a click on a destination, on the button of the rail and on the search made no animation and asked for no frame, and the pill was under its
destination at once. The script of a frame takes 0.2 to 0.3 ms at the median and 0.7 to 0.9 ms at the 95th percentile while the rail is awake (0.1 and 0.3 ms
before): the loop of the rail reads the layout of the mark and of the five icons before it writes any style, which took it from 0.3 to 0.4 ms and from 1.0 to 1.6 ms when it read after each write.
The frames of every motion were read in the light and the dark theme and in two tinted schemes (blue and green), at 1280 and at 360 px wide: the
colours are roles of the scheme (the pill is `secondary-container`, the mark of a match is the primary at 24 % and, in the row that is selected, the colour on
`secondary-container` at 22 %, and the wash of a device that has just paired is `primary-container`), and the only colours of the frame that are not are the
shadow of the pill (black, up to 20 %) and the band of light over the code, which lies on the white that a code has in every theme.

### Refresh rate

A frame has 8.3 ms at 120 Hz, which every client is built to keep within:

- mygo: the toolkit draws at the refresh rate of the display, and the desktop draws a
  frame when something changes (see Motion). Where the CPU draws the window (no GPU, as
  in virtual machines and WSL), a transition that scales redraws every pixel of the page
  in each frame and takes 10 to 40 ms, which is why the toolkit's transitions only fade
  there (`kit.Env.Software`, set from `Painter.Accelerated`). The overview's map goes past it
  there while its water flows (only while it is awake: [awake on touch](#awake-on-touch)), when a frame of it takes about 5 ms at 1x and 15 ms at 2x. While it is turned it is drawn with fewer shapes (see
  [Pictures](#pictures)), and takes about 10 ms at 1x and 16 ms at 2x, the map of every official plugin of vfox too
  ([memory](memory.md#motion-and-memory)).
- Web interface: animate
  `transform` and `opacity`, which the compositor runs without the main thread
  of the page, and not `left`, `top` or `height`; the fold of a row that comes or goes, which has to
  change the room that it takes, is the exception, and animates `grid-template-rows` from `1fr` to `0fr`; the pill of the navigation
  (one small element, whose corners a scale would scale) and the height of the command palette as it follows its list are the two others ([the
  motion of the frame](#the-motion-of-the-frame)). A long list sets
  `content-visibility: auto`, so that opening its page lays out only what is on
  the screen (the plugin cards took 58 ms to lay out on a phone six times slower
  than a desktop, 16 ms with it).
- Android: many phones keep ordinary windows at 60 Hz, so mygo's Android host asks the
  display for its highest refresh rate, with `Surface.setFrameRate` on Android 11 and later
  (`SurfaceWindow.kt` of mygo), and the phone app runs in that host.

## Pictures

The [overview](ui-spec.md#overview) draws two pictures, on the desktop and in the phone app with the
painter of mygo (`mygo/ui/picture`) and in the web interface on a canvas, from the same scene
(`mygo/core/scene`, which `mygo/state/scene` lays out and [`/api/scene`](remote-protocol.md#scene)
answers): the work that runs as tasks, the installations on their way first among it, and a map of what is in use. They are soft solids and shapes
of Material 3 Expressive in the colour roles of the scheme, so that they follow the seed colour and the
dark theme. A drag turns the conveyor around its vertical axis, and the map around it and from above; a
turned view goes on for a moment when it is let go, on a spring, and a drag opens nothing. The phone
app, and the web interface on a touch screen, turn them sideways only, so that a vertical swipe scrolls
the page.

**The activity** pictures the work that the application runs as tasks, in the picture of the function that a task is of
([the pictures of the functions](#the-pictures-of-the-functions)): the installation that runs, or else the one that ended last, at the
stage that vfox said it reached (resolve, download, verify, unpack and done), with how far its download has come and how many
installations wait, on the conveyor, and the work of the other functions on the other four pictures. Nobody chooses the picture:
the header of the activity has the way to all the tasks and no choice, and none is kept. A press opens the list of the tasks.

- **Conveyor**, the picture of the installation: a room with a belt through it, and the parcel that goes from station to station.
  The room is a wall and a floor lit by a beam of light with dust in it, with large soft shapes of Material 3
  on the wall that the view turns past at a speed of their own each; its light takes the mood of what
  happens in it (the green of a version that landed, the red of one that failed). A wide window spreads the room out: the
  distances along the belt grow with the width, to 1.6 times, and with them the places of the stations, the tray and the shelf, which
  has up to three bays; lamps hang from the ceiling on cords between the stations, a hatch with a curtain of strips is in the wall
  behind the tray, there are crates by it and by the shelf, and tape marks the walk on the floor. The belt has slats that
  move as far as the parcel goes, rivets, rails, two rollers and a glint that slides along it. Each
  station is a gantry with a lamp (it blinks in a code while its stage runs, shines steadily once it is
  over and pulses where it failed), two meshing gears and a machine that does what its stage does: a glass that sweeps over the parcel while it resolves; a funnel that bits fall into
  while it downloads, with its steam and a gauge; a stamp that rises slowly, falls and strikes, after a beam
  has scanned the parcel, while it verifies (a ring goes out from the strike and sparks fly); and a hook on
  a rope that lifts the back flap of the box while it unpacks, with light and dust coming out of it. The sign
  of a station is a circle that morphs into a nine-sided cookie while its stage runs, into a sun once it is
  over, and into a soft burst where it failed, with the name of the stage over it; a wavy ring around the
  sign of the download shows how far it is. The parcel carries the avatar of the plugin on a label, fills
  with the download as a liquid, squashes under the stamp, opens its four flaps as it unpacks, and what it
  holds flies to the shelf, where the version lands with glints and confetti; where it failed, it shakes
  and slides into a bin that smokes. A green helper walks beside the parcel, looks at the pointer, blinks,
  hops, cheers where a version landed and droops where it failed. Installations that wait stand in a tray at
  the start of the belt, and the shelf holds the versions installed before, each with the shape of its plugin, and a footprint
  where the next will stand. On a narrow window the view follows the parcel, and the tray, which is out of the view for
  most of an installation, is a chip in the top left corner, with the shapes of the first of the installations that wait and the
  words that the tray has (none of its own).

  The picture is [awake on touch](#awake-on-touch). While it is touched it has all its detail, every part
  on a spring and a beat of its own (a lamp, a gear, a mote of dust and a decal share no clock): what moves
  by itself is `neutral + energy · motion(phase)` of the clock of the picture, never the time, so that it
  slows and comes to rest with the tail, and the gears come to a tooth. The pointer is seen in it: the
  helper looks at it, the signs lean to it and the tiles of the shelf lift, the wall and its light shift as
  if the view leaned to it, the motes drift off it, a light follows it, and a press throws the parcel up and
  rings on the floor. The end of an installation is loud, in a way that reads without a colour: where a version lands the light of
  the room swells for half a second (the lamps surge, the window and the shapes on the wall with them) and the confetti grows with
  the width, with a shower from the ceiling where the window is wide; where one fails the lamps go out three times, the room is
  jolted as a whole, a red beacon flashes over the station that jammed and sparks fly from it. The picture comes in as it is first
  drawn, in about 1.3 s and no longer than the burst of its clock (its lamps are lit one after the other, its signs pop and overshoot,
  the hook, the glass and the stamp settle, the helper drops in and squashes, the tiles of the shelf rise), and it rests with its
  lamps lit, the steam of its pipe hanging where it rose and the plugin shapes on its shelf, which is never an empty room; the
  entrance is a function of the age that the clock tells, so that a clock that stops early leaves the composition. The
  picture of the end of an installation is the same whatever touched it and whatever it showed before
  (`TestTheConveyorEndsInTheSamePictureWhateverItShowedBefore`), and with less motion it is that composition
  at once, the pointer included. A test takes each of its twenty-nine kinds of detail alone and holds
  it to what it must do (`TestEachDetailOfTheConveyorDrawsAndMoves`), and the three clients draw it with
  the same numbers (`mygo/ui/picture/conveyor*.go` and `mygo/web/src/conveyor-*.ts`, which
  `conveyor_golden_test.go` and `conveyor-motion.test.ts` hold to one another).
- **Orbit**, the picture of the use: the version in use is the sun in the middle of a sky, and the other versions are beads on a ring round it.
  The task is the bead that carries its plugin; it waits on the ring, goes round it while the task runs, and as the task ends it trades places
  with what is in the seat, or is thrown back from it, or dims; the scope that it acted in reads in the sky, as a ring round the whole picture
  for the user or a frame round the seat for one folder; it blooms the whole sky as a version comes in ([the orbit](#the-orbit)).
- **Loom**, the picture of the plugins: a warp-weighted loom seen from the front, on which each task weaves its plugin into one cloth. The
  cloth hangs from a beam across the whole width of the picture, with a hem under the beam and a selvedge down each side. It is made as
  cloth is: the warp runs through it from the beam, a pick of weft crosses it at every row with light on the one and shade under the
  next, slubs and folds that lean with the pointer break it up, and a sheen crosses it, so that it reads as cloth and not as a chart.
  Its stripes are the tasks. The older ones, at the top, are the cloth that was woven before: of no plugin and with no name, each with
  a pattern of its own (pinstripes, a check, dots, a zigzag, two lines); below them the tasks that ended, the oldest first, with the
  name of the plugin beside the stripe where the picture is wide; and at the fell, the line where the weaving is, the task that is
  shown. A task that waits is a hollow place. Under the cloth hang the beater, the warp that is not woven yet, loose in bundles over a
  lease rod and tied to weights (shapes of Material 3 on cords), and the shuttle, which rests on the beater with the shape of its plugin
  in it; a hollow place for each of the first three tasks that wait lies under the beater. A line under the picture says
  `Title · Status` in the words of the list of the tasks, with a spool for each of the first three that wait and a chip that says how
  many do. With no task at all the cloth is whole, in the patterns of the cloth that was woven before, and a label with the sign of the
  plugins is sewn on to it: a finished composition and not an empty box, wide or narrow.

  What a task does to its plugin is the story of its stripe, and it reads at a glance (`TestTheLoomReadsDifferentlyInEveryState`: of the
  nineteen states no two are fewer than 1,400 pixels apart, and those of one operation no fewer than 16,000):

  | Task | While it runs | Where it succeeded |
  | --- | --- | --- |
  | `addPlugin` | a slim stripe is woven in: the shuttle crosses to and fro, laying fresh weft behind it with the shed opening ahead of it, and the beater strikes at each turn | the stripe is beaten out to its full height |
  | `removePlugin` | a full stripe comes undone: holes open and close in it, loose ends hang from them and fibres fall | the stripe is closed in a seam of stitches, its name faint |
  | `updatePlugin` | the pale old tone, over which a soft band of the new colour sweeps again and again | the stripe is whole, with glints |
  | `updateAllPlugins` | a ribbon of three colours, over which a shimmer passes from one stripe to the next | the ribbon is whole, with glints |

  Where a task fails, the weft snaps, in a stripe of any operation, at a place that the operation picks and that says nothing of how far
  the task had come: a gap and a hollow place follow, a knotted thread hangs from the break with the stamp of the error on it (a soft
  burst with its sign), the cloth is washed in the colour of the error and shakes for 0.6 s, the beater drops, and the weight in the
  middle lets go and falls on its cord, in the colour of the error (`TestTheLoomShowsAFailureInTheColourOfTheError`). Where it was
  cancelled, the stripe is cut slantwise, at a place that the operation picks too, and its wisps fray. That vfox said a line while a task
  runs is a bead that runs along a thread from the edge of the cloth to the shuttle: the picture **never shows or reads the line**, and
  a changed line makes the same bead whatever it says (`TestTheLoomShowsThatVfoxSaidSomethingAndNotWhat`).

  **What it draws is what the application knows, and no more.** Of a task: its operation, the plugin (the name of its stripe, and the
  colour that its weave takes from the roles of the theme), how it stands, and that vfox said a line. The version, the folder, the error,
  the environment, the scope, the stage, the progress and the number of a parcel are not drawn, and a parcel that has no version draws
  none (`TestTheLoomDrawsOnlyWhatTheTaskSays`); the words in the picture are the names of the plugins and the line under it
  (`TestTheLoomSaysNothingButThePluginAndTheWordsOfTheTasks`). It adds no word to the interface.

  **Awake**, the loom moves in thirty kinds of detail, each on a phase and a pace of its own: the grain and the pegs of the beam, the
  threads of the cloth, its folds, the sheen that crosses it, the shaft of the lamp and the lint that drifts in it, the swaying of the
  loose warp, the beater that idles and strikes, the weights on their cords, the fraying ends, the turns of thread on the spools, the
  trail of weft behind the shuttle, the shed, the pointer's light and the ripple of a press, the selvedge, the ties, the lease rod, the
  tabs of the operations, the seam, the falling fibres, the bead of a line, the sweep of the new colour, the shimmer, the glints, the
  glow of a success, the wash of a failure, the patterns of the cloth that was woven before, the hem and the label of the bare cloth.
  A test leaves each out in turn, in the scene that shows it, and asks that the frame change, and that ten of them at the least move
  between two moments of their scene (`TestTheLoomHasTenKindsOfDetailThatMoveOnTheirOwn`). Each of those that moves is
  `amplitude · energy · sin(phase · rate + offset)`: at an energy of 0 it is exactly the shape that was drawn, and the picture is the
  same whatever touched it (`TestAPictureAtRestIsTheSameWhateverTouchedIt` and `TestTheLoomAtRestIsTheSameAfterAPress` compare the
  frames, pixel for pixel). The last frame that a picture draws before it sleeps is the one at rest, and no frame follows it: so a spring
  that is still going in it is taken to its target at once, unless it was set going in that very frame (`TestTheSpringsOfTheLoomGoToTheirTargetsWhereThePictureRests`).

  **What a touch and a change of state move is on a spring of its own for each part** (`kit.Expressive`; `SPRINGS` in the web
  interface): the presence of the light, the pointer's place, the press, the beater, the shuttle, the height of the stripe that grows,
  the cheer, the stamp, the weight that falls and at the most twelve weights, besides two springs of the loom's own light that are
  tuned and not taken from the scheme: one for the glow of a success and the wash of a failure (critically damped, stiffness 100, held
  for 0.32 s and 0.3 s), each of which takes about half a second (0.45 s above a third of its peak,
  `TestASuccessLightsTheClothAndAFailureDarkensItForHalfASecond`), and one for the bead of a line (stiffness 24, about a second to
  run its way). The pointer lights the loom around it (the state layer of the primary colour, paler on a dark surface, where white on a
  light surface would be lost); the loose warp leans away from it, the weights swing towards it and the folds of the cloth lean. A
  press raises and strikes the beater, sends a ripple of light out from where it was across the cloth (1.4 s) and along the loose warp
  (1.8 s of the phase of the clock), and throws the weights near it away from it (`TestTheLoomAnswersThePointerAndAPress`). How far each
  kick takes its part is kept by a test (`TestTheKicksOfTheLoomTakeTheirPartsAsFarAsTheyAreSeen`): the weights are thrown up some 5 dp
  by a success, the beater is struck some 3 dp by a press and dropped some 3 dp by a failure, and the weights near a press swing 0.35
  radian. A new task grows its stripe from nothing on a spring that overshoots.

  **The celebration** is thrown from the cloth itself, from across the whole stripe that was woven: sixteen pieces and one more for
  every 18 dp of the width of the cloth, at the most sixty-four, each 6 to 13 dp across at 360 dp wide and up to 1.9 times that from
  1060 dp on. An addition and an update of everything throw confetti, an update sparks, and a removal half as many pieces of small grey
  dust that falls. A piece fades before it reaches the lower edge of the picture, and the places that the loom works out for the pieces
  that are seen (before they are held inside) are inside it (`TestTheCelebrationStaysInsideThePictureAndGrowsWithIt`). The change of
  light of a success and that of a failure are as loud as one another and as readable: the cloth that was woven before is 27 levels
  brighter at the most where a task succeeded, and 31 levels redder where it failed.

  The web interface knows where the pointer is from the events of the element of the picture, which captures the pointer as a press
  begins (`watchLoom` in `loom-state.ts`); the desktop and the phone app are told by `watchLoom` (`loom_state.go`) once `activity()` has
  the picture call it for its element; where it has not, and where the painter says only that the pointer is over the picture or
  presses it, a breeze passes along the loose warp in its place. Shapes are upright rounded boxes, in steps where there is light, with
  a blurred shadow for what glows (a fill that is turned costs 44 µs, one that is not 0.3 µs): only the weights, the shuttle and the
  pieces of the celebration are paths, which are made once and kept (a piece is the shape of a weight, scaled and turned), and the three
  clients draw the picture with the same numbers (`mygo/ui/picture/loom*.go`, `mygo/web/src/loom-*.ts`,
  which `loom_web_test.go` holds to one another, function by function, and by a table of what the small functions give, which
  `loom-state.test.ts` holds its own to).
- **Locks**, in the language of the map: the migration of the installed versions to another folder (`vfox migrate`) is a flight of canal
  locks. The old folder is the upper basin on the left, where the water stands highest, the new folder is the lower basin on the right, where
  it stands lowest, and between them are three chambers (two where the picture is under 560 dp wide), each shut by a gate that stands in a
  tower. Two boats carry crates, which are no version in particular, and go round while the task runs: a boat sails in, the chamber before
  it fills, the gate lowers, the boat glides through, the gate rises and the chamber drains, from chamber to chamber, in a lap of five hops
  of 2.4 s (four in the narrow picture) with the second boat half a lap behind. **The work claims nothing of how far it has come**: vfox says
  no progress of a migration, and the picture draws only what the task says (its status, its target and its error, the tasks that wait and
  the one that ended), so a cycle that repeats until the task ends is the honest picture of work whose end is not known, and it is a function
  of the clock of the picture alone (`lockCycle`: the same at the same phase, and at phase 0 with less motion). Where the task ends, the
  picture shows how. **Succeeded**: the boats lie in the lower basin, a flag rises on its mast over bunting, rings of light spread from the
  plaque of the folder and stay as a glow, and the lamps of the gates are warm. **Failed**: a gate in the middle of the flight jams, half open
  and skewed, with a warning plate and a red lamp; the chamber before it is tinted red at half its height, with a boat stuck in it, tilted, and
  a leak; the first line of what vfox said is written, as data, in a pill in the ground. **Cancelled**: the gates are shut, the boats are home
  and a barrier with the sign of cancelling lies over the first gate. **Queued**: a pile of crates, one for each task that waits and five at
  most, stands on the coping by the first tower, a hoist swings a crate on its hook and the lamp of the tower is lit, and the chip that says
  how many wait is in the corner. **None**: a calm canal with the boats in the upper basin. An old task at rest is the picture of its end.
  The states differ at a glance, which a test counts in pixels (`TestTheLocksReadDifferentlyInEachState`).

  The picture says only what the task says, in the words of the tasks: a chip with the status (`Status.Of`) and the icon of what became of it,
  the folder that the versions go to (`Parcel.Target`) on a plaque that hangs on the wall of the lower basin, cut in its middle where there is
  no room, so that its end, which says which folder it is, stays, the chip of those that wait and, where the task failed, the first line of its
  error. The line that vfox said last is never drawn, nor is a stage, a percentage or a count of the work
  (`TestTheLocksDrawWhatTheTaskSaysAndNothingElse`); `picture.Says` names the picture for assistive technology. **It adds no word to the
  interface.**

  The picture is a place in a landscape, drawn in layers from the far to the near, in the colour roles of the theme: a sky of ten bands that
  gather the colour of the horizon, with a sun, clouds, motes and two rows of hills by day, and a moon, stars and fireflies by night (a surface
  that is dark has the night); the bank, with the house of the keeper, whose chimney smokes, poplars, bushes and flowers; the walls of stone of
  each body of water, in courses with ladders, moss and drips; the water in front of them, drawn towards blue where the theme has none, in
  five bands of depth, with three rows of crests, glints and shafts of light, lilies, ducks, fish, foam and the reflection of what stands on
  it; the towers with their gates, wheels, culverts and lamps; the boats with their wakes and reflections and, at a mooring, a rope to a ring in
  the wall; birds on the towers, reeds in front of the water and an insect that perches on a reed. A lamp says what became of its gate: dim
  where it is shut, bright while it is open, warm once the task succeeded, red and pulsing where it jammed; the lamp of the first tower says
  that tasks wait. Shapes are flat rounded boxes and rings, with no gradient and no path, so that a frame allocates nothing of its own for
  them, and the three clients draw the picture with the same numbers (`mygo/ui/picture/locks*.go`, `mygo/web/src/locks-*.ts`, which
  `locks_web_test.go` holds to one another, function by function, and by their constants and tables).

  There are twenty-five kinds of small detail (`lockKinds`), and a test leaves out each alone to see the picture change
  (`TestTheLocksHaveManyKindsOfDetailThatEachShowOnTheirOwn` on the desktop, `locks-draw.test.ts` in the web interface). Awake, the picture
  moves in more than thirty places, each at a pace and a phase of its own, every one of them `amplitude · energy · sin(phase · rate + offset)`:
  at an energy of 0 they are exactly the shapes that were drawn, and the picture is the same whatever touched it. What answers the pointer is
  on springs that go past where they stop and come back (`kit.Expressive`; `SPRINGS` in the web interface), and is where it rests once the
  picture is. The reeds lean away from the pointer, the lamps near it shine, a bird hops as it comes near it (and, where it is not known where
  the pointer is, the birds hop one after another as it comes in), the water rings where it passes, fourteen rings at most, each lasting 1.4 s
  of the phase of the clock, the far hills lean with it, the insect that perches on a reed comes to it, the boats lean to it and a soft light
  goes with it. A press splashes where it lands in the water and throws drops, knocks the reeds and the gates near it, flashes the lamps, has
  the birds hop, dips the boats and swings their ropes, swings the plaque and puffs the chimney, and leaves no mark once the picture rests. A
  hover changes 4.0 to 7.2 % of the pixels of the picture and a press 4.2 to 9.5 % more
  (`TestTheTouchOfThePointerIsSeenAndAPressMore`). Where the task fails, the water of the chamber that jams sloshes, and where it succeeds the
  lower basin swells and the plaque swings. The desktop and the phone app are told where the pointer is by `watchLocks` (`locks_state.go`);
  the web interface by the pointer events of the canvas of the picture (`stateOf` in `locks-scene.ts`), which asks nothing of the element.
- **Rhythm**: the picture of the removal of a version, a stage where a piece of music plays and ends. The piece is the removal: it plays on a
  lane of glass in the middle of the stage, with the plugin conducting above its lights; the removals that ended stand to its left as short
  lanes, the newest nearest, and those that wait stand to its right, the next one nearest (up to three at each side where the picture is wide,
  one in a narrow one), each with its lamp, its ladder of lights, its version and its plugin. Behind them a skyline of bars (90 at 1280 dp),
  each with a cap and a reflection, dances; a rig of lamps (nine at 1280 dp) hangs from a truss whose small lights chase one another and sweeps
  three cones of light each across the stage, with a pool where each lands; curtains hang at the sides, a stack of speakers stands at each end
  where the picture is 1000 dp wide or more, and the footlights and a staff with the double bar of its end run along the floor. In front of the
  lanes the motes drift in the light and the notes of the groove rise from the pads, and the conductor, a large soft shape in the shape and
  colours of the plugin with its initial, holds a baton. It is drawn in the colour roles of the theme, on surface containers, with the primary
  colour only where something runs.

  **What it draws is what the application knows**: the plugin, the version, how the removal stands, the last line that vfox said and, for a
  removal that failed, its error. It knows no size and no progress, so it has no percentage and no stage and does not pretend to either: while
  the removal runs it plays a steady groove (the bars rise and fall, the pads light in a pattern, notes drift up and the baton beats), which
  is not a bar that fills. Its words are data (the plugin and the version, the line, the error), the words of how the removal stands, which
  the page gives it (`Status.Of`; `texts.status` in the web interface), and the chip of those that wait; it has no word of its own, and
  `TestTheRhythmWritesNoWordOfItsOwn` reads its source for one. Two removals that differ only in what it does not draw (the task, the
  environment, the target, the scope, the stage, the progress, the error of one that did not fail, what a removal that is not the one that
  plays said last) draw the same picture, and two that differ in what it draws do not
  (`TestTheRhythmDrawsWhatTheParcelSaidAndNothingThatItDidNot`, and `rhythm-draw.test.ts` of the web interface).

  **The piece ends as a piece of music ends**, and the end is not the groove played backwards. A removal that succeeded gives a last chord: the
  bars sink one after another from the left to the right, each on its own spring, the lamps go out from the sides in with the middle one left,
  dim, the curtains draw a little, the notes thin to one soft one, and the lane is left empty, with the half rest and the double bar of the end
  in an afterglow that stays. One that failed gives a sour note: the baton stops in the middle of its beat, the bars and the beams hold where
  they were, the beat stutters on the last pad in three blows, each weaker than the last, the lane flickers in the colour of the error and stays
  lit in it, the curtains shake and the speakers rattle for a moment; then the bars slump, a quarter of them stuck high, and the baton falls. One
  that was cancelled pauses: the music stops, the bars and the beams hold in the air and then relax to a low arch, the baton is set down, and the
  lane is left grey with the mark of a pause. One that waits holds its breath: its lane swells and fades slowly, the baton is raised, and the
  stage only murmurs, at 0.4 of the groove that it dances to for a removal that runs (`waitingGroove`;
  `TestAStageThatWaitsMurmursWhereAStageThatRunsDances`), since nothing is played yet; the share moves on the slow spatial spring, from where
  it was, as a removal that waited begins to play or goes back to waiting, so that the bars do not jump
  (`TestTheGrooveOfTheStageMovesOnASpringAsTheRemovalBeginsToPlay`, and `rhythm-memory.test.ts`). Each state reads at a glance, at rest as well
  (`TestTheStatesOfTheRhythmReadAtAGlance` compares the pictures and counts the red of the one that
  failed), and each end is played and is not one moment (`TestTheEndOfThePieceIsPlayedAndIsNotOneMoment`) and is over within the tail
  (`TestTheEndOfThePieceIsOverWithinTheTail`): the end is a function of the time since it came, in closed form (`rhythmStep`, on the springs of
  the design system), so that the stage is settled about 1.8 s after it, the shake of the curtains is over in 2 s and the rattle of the speakers
  in 3 s, and the picture at rest depends on how the removal ended and on nothing that touched it
  (`TestTheRhythmAtRestIsTheSameWhateverTouchedItAndHoweverItCameThere` compares the frames, pixel for pixel).

  Awake, the stage moves in more than a dozen kinds of places, each at a rate and a phase of its own: the bars and their caps, the lamps and the
  aim of their beams, the small lights of the truss and the footlights, the motes, the baton, the sway, the swell and the bob of the conductor,
  the ladders of the lane and the cap of each, the lights of the pads, the folds of the curtains, and the woofers and the tweeters of the
  speakers. Each is `amplitude · energy · sin(2π · phase · rate + offset)`: at an energy of 0 it is exactly the shape that was drawn
  (`TestTheMoversOfTheStageLieStillAtRestAndMoveByABeatOfTheirOwn`). The picture has 23 kinds of small detail (the wash, the afterglow, the
  staff, the skyline, the caps, the reflections, the truss, the beams, the pools, the curtains, the speakers, the short lanes, the ladders, the
  pads, the lamps, the conductor, the baton, the rest mark, the notes, the motes, the sparks, the footlights and the small lights of the truss),
  and a test leaves each out by itself to see that the picture is not the same without it
  (`TestEachDetailOfTheRhythmIsDrawnAndShowsWhenLeftOut`; `rhythm-draw.test.ts` for the web interface). What ends by itself, a note, the hit that
  it makes and the waves that follow it, goes by the time of its own and is over within the tail (a note rises for 1.2 s, its hit lasts
  0.7 s). What answers a hit is a spring of its own for each part, one that goes past where it stops and comes
  back (`kit.Expressive`; `SPRINGS` in the web interface): the pad on the fast spatial one, the bars near it on the default spatial one, the
  conductor on the slow spatial one and the flash of its light on the slow effects one. A frame takes the answer of a spring in its closed form,
  as a blow lands on it (`rhythmBlow`, which `TestTheBlowsOfTheStageAreTheAnswersOfTheirSprings` holds to the spring that steps), so that it
  allocates nothing for it and a hit leaves no mark once it is over; the numbers of the end, of the blows and of what each bar, mote and spark
  has of its own are held to a table that the desktop and the web interface share
  (`TestTheNumbersOfTheStageAreTheSameOnEveryClient`, `rhythm-motion.test.ts`). The pointer lifts the bars near it, lights the short lane that
  it is over and has the conductor look at it; as it comes in, a wave goes out from the pad nearest to it, a pad every 55 ms, as one does at
  the entrance of the picture, a pad every 70 ms. A press puts every pad down on a spring, has the conductor crouch, and sends from the pad
  nearest to it a stronger wave of hits with sparks, a pad every 38 ms. The web interface knows where the pointer is from the events of the
  element of the picture (`watchPointer` in `rhythm-memory.ts`); where the painter says only that the pointer is over the picture or presses
  it, which is all that the desktop and the phone app say until `watchRhythm` (`rhythm_stage.go`) is called with the element and its clock,
  the waves go out from the pad in the middle and the bars and the conductor do not lean. The picture adds no word to the interface. It
  costs more than the one that it replaces in the shapes that it draws, and no more in time, for the reason below. The web interface has no
  filled icons for the removal that runs, the one that was cancelled and the one that waits (the sprite has `#i-delete`, `#i-close` and
  `#i-hourglass-empty`, where the desktop draws their filled shapes).

**The map** is a watershed: the plugins are springs at the back, the versions that are used pools on the
way, and the projects and the global versions islands at the front, joined by rivers. A river is narrow,
and no wider than a width in dp whatever the size of the window is: 12 dp across at the most, where a node is
30 (7 dp where a node is 26, on a crowded map), so that rivers neither run into one another nor
compete with the nodes that they join; it tapers and swells on its way within that. A missing version
is a dry bed, and a version that installs fills its bed as far as its installation has come, in the
tertiary colour, with a spinner. A band with more than six nodes stands them in rows, in a zigzag from
side to side. Pointing at a node, or moving to it with the arrows of the keyboard (left and right through
the nodes of a band from one side to the other, up and down to the nearest node of the next), lights the
nodes that it uses and those that use it and fades the others; a press, Enter or Space opens it. The map
starts facing straight on, is turned between 21° and 62° from above (a narrow window looks further down)
and 52° to either side, and shrinks as far as it takes to stay whole. As it appears, the shapes of its
nodes grow into place while their names fade in, and the pills of versions fade in whole; pointing at a
node grows its shape or its pill, not its text. Its names and pills are written in the weight of the
labels of the type scale, and the initials of its plugins as those of the avatars.

A map with more versions in use, plugins, or projects with the global versions than 12 (8 on a narrow
window) is **crowded**, as with every official plugin of vfox. Each version in use is then merged into
the spring of its plugin (`scene.Map.Merged`), which shows under its name the version that asks for
attention most (one that installs, then one that is missing, then the global one, then the newest) with
the number of its other versions in use (`+2`); pointed at, it names up to three of them. The springs
stand in rows at the back, four across on a narrow window, five on a medium one and seven on a wide one,
or fewer, down to three, where the versions of those beside one another would meet, as on a narrow phone
with large text, and the projects in rows in front, every other row half a place to the side; the picture
grows taller with its rows, up to 1200 dp times the scale of its text. The rivers are narrower still, and
those that rest are pale lines 2.5 dp across, with no rim or current, until what they join is pointed at; the nodes fade in without
growing, have no shadows, and stand at the same place within a pixel, so that each shape and icon is one
mask of the glyph atlas: which keeps the memory of the picture on a phone within its budget. Up and down
move to the row behind and in front.

Awake, the map moves in more than a dozen kinds of small detail, each at a pace and a phase of its own and none at an even pace, every
one a function of the energy and the phase of the clock of the map (`mygo/ui/picture/atlas_life.go`, and `mygo/web/src/atlas-life.ts`,
whose numbers `atlas_life_kernel_test.go` and `atlas_life_web_test.go` hold to those of the first, table by table). The islands breathe in
their own shapes (`kit.Breath`, a phase for each) and float over their places, with the contact shadow on their pool smaller and paler as they
rise, a rim of light at the top left and a pool that swells a little behind them; the contours of the land glimmer one after another; pebbles
and tufts that sway lie on the land, off the nodes and the rivers. Two lanterns drift down each river, with a wake, a reflection and a glow,
glints twinkle on its water and rings spread where it reaches its pool; the front of an installation is a pulsing spark and bubbles rise from
the pool that fills; a dry bed has a haze of motes of the colour of the error over it, the dashed outline of a version that is missing shivers
and the badge of a project that is missing pulses. The shadows of two clouds and a patch of light cross the land with the parallax of their
depth, and fireflies hover over it. A cloud is a soft shade, a chain of seven discs of a radial gradient that is darkest in the middle and fades
to nothing at the edge on a smooth step, laid along the longer side of its ellipse and as thick as 23 % of its length at the least, so that a thin
one is one cloud and not a string of pearls: it has no band and no stair, where the nine stadiums that it was drawn with before were a grey cigar
(`atlas_cloud_test.go` measures the steps of its shade along a line and the second differences, which the old drawing fails at 11 to 12 levels of
the 8 bit red against 3 to 4 now). The shadow is tinted with the colour of the theme on a light ground and black on a dark one. The pointer is what answers: it lights the land under it (eight layers, up to 64 dp out), leans every
island within 170 dp of it towards it by 3.2 dp at the most, on springs that let go as it leaves, and leads the fireflies, which flock round it
and fly home as it goes. Pointing at a node, or moving the keyboard to it, lights its path: the rivers of the nodes that it uses and those that
use it glow on a spring, in their rim and their width, and run faster with their lanterns, while the rest dims. A press sends a ring of dots out
over the water from where it was, and a node whose state changes pops from a larger size and sends a ring in the colour of what it became
(twelve rings at the most, each lasting 0.9 s, spread on a critically damped spring and faded on a curve that goes slower at the end). The map
at rest is a calm, lit chart: the pebbles, the tufts, the lanterns, the glints and the upright islands are as they were laid, and the clouds, the
fireflies, the light of the pointer and the rings are gone with the energy. What the life keeps (the hashes of the names, the seeds, the paths,
the lists and the springs) it keeps between frames, and what it draws is upright discs and rectangles, which the toolkit draws with no mask, but
for the islands that breathe: one path that stays where it was laid, under one transform, moved in steps of a quarter of a dp, so that its mask
never changes. While a drag turns the map on the processor, the life is left out with the other shapes that are turned (`atlas.light`). A crowded
map has no rim of light on its islands anywhere, which is a path more for each plugin, so that the pictures of a phone and of a computer look alike
(`TestThePicturesWithoutMasksLookAsThoseWithPaths`); and on the processor of a computer, where its frame takes 27 ms already, it is calm: no light
of the pointer, no lean, no ring and no cloud (twenty-one gradients are 1.5 ms of a frame: `TestACalmMapHasNoCloudsOverItsLand`). Where the masks are cheap, on phones and on a GPU, it has all four. The web interface draws the same on its
canvas, with a track of the pointer of its own (`atlas-touch.ts`), and its crowded map is awake on touch as the others are, with the tail of 8 s:
a canvas is drawn by the graphics card, and Chrome measured the script of a frame of a crowded map (20 to 36 plugins and 8 projects, at 1100 and
360 dp, light and dark, under a load of 6 to 11) at 1.9 to 4.5 ms at the median and 2.6 to 13 ms at the 95th percentile, the frame of the map that is not
crowded at 2.2 to 2.7 and 3.9 to 7.6, with the frames of both coming 24 to 30 a second, and none at rest.

Motion follows the [springs](#motion), and the pictures are [awake on touch](#awake-on-touch): frames are
drawn only while something moves, 30 a second for the activity and 24 a second for the water of the map.
Each is awake as it appears (the map for the 1.4 s that its water takes to flow in, with no tail after it), while the pointer, a finger or the keyboard is on it or the wheel turns
over it, and for a tail after the last of these, with its motion easing down across it (2 s on the desktop,
3 s in the phone app, 8 s in the web interface); the activity is awake besides while a task runs
or ends, and the map while something installs. Then the picture rests, in the composition that it draws with
nothing moving by itself, and draws no frame. The water of a crowded map, whose rivers that rest
have no current, flows on after the map appeared only while something installs and, on a GPU, on phones
and in the web interface, while a node is lit; in the web interface, where a frame of it is cheap, the map is awake besides while the
pointer is over it, wherever, as every picture is, so that the light of the pointer and the lean of its islands follow it
(`atlas-crowd.test.ts`, and the check in Chrome that the pointer wakes it, crowded or not). On the processor of a
computer, where a frame of its
whole flow can take longer than there is between two frames, an installation moves only the front of
its water and the spinner of its version. With less motion the
pictures stand still and show each stage as it is reached.

While a drag turns the map on the processor of a computer, a frame has to come as fast as the pointer moves, and a shape
that is turned costs the toolkit many times as much as one that stands. So until the map has come to rest, which includes the
moment that it goes on by its spring once it is let go, it is drawn with the turned shapes that it can do without left out
or drawn as shapes that stand (`atlas.light`): no contour lines of the land, no current in the rivers, no dashes and cracks of the beds and no
reeds; a river that rests is a string of discs in place of bars, and a pool is a polygon filled in rows in place of a turned
ellipse. A frame has 16 turned shapes in place of 920 (the map of every official plugin) or 510 (the example map). Where a GPU draws the window, on
phones and in the web interface, the map is drawn whole throughout. Its shapes are back as soon as the spring is at rest, and do not come and go as it swings
across the place where it ends.

The text of a picture grows with the text of the system (in the web interface, with the font
size of the root element of the page) up to 130 %, beyond which names would meet one
another. What the pictures say is beside them in text that grows without
limit: the stages under the activity, and the lists of what is in use. A picture takes
the keyboard focus, with its ring, and its accessible name says what it shows, which for
the map includes the node that the keyboard is on.

### The pictures of the functions

The activity is not an animation that the person picks: it is the picture of the function whose task it shows. The installation has the
conveyor, the one with the most detail, and four other functions of vfox that the application runs as tasks have the orbit, the loom, the
locks and the rhythm. The header of the activity has the way to all the tasks and no choice of a picture, and none is kept; the picture
changes by itself as the work does.

| Operations of the tasks | Family | Picture |
| --- | --- | --- |
| `install`, `installUse` | `install` | conveyor |
| `use`, `unuse` | `use` | orbit |
| `addPlugin`, `removePlugin`, `updatePlugin`, `updateAllPlugins` | `plugins` | loom |
| `migrate` | `migrate` | locks |
| `uninstall` | `uninstall` | rhythm |
| `link`, `linkDetect`, `aliasSet`, `aliasUnset`, `doctorAdopt` | none | no picture |

**Why these functions have a picture, and these pictures.** A function has a picture where the person waits for it or where it
changes what they will check afterwards, and where the application knows enough to draw something true of it. The installation is the
longest work and the most watched, and it has stages and a download that comes along: the conveyor shows them. Using and unusing a
version is the most frequent change of the toolchain, and what the person checks afterwards is which version is in use and where (for
the user or for one folder): the orbit shows that. Adding, updating and removing plugins take seconds on the network, often several in
a row (`updateAllPlugins`): the loom weaves a plugin in, and unweaves it. A migration is long, risky, and moves whole folders, which
nothing else may touch meanwhile, so it is the work that is worth watching and has a risk to say: the locks lift the versions from one
folder to the other, a lock at a time. An uninstallation takes seconds and deletes, which a person wants to see happen and see end: the
rhythm ends a beat at a time, and rests. The functions that have none (`link`, `linkDetect`, `aliasSet`, `aliasUnset`, `doctorAdopt`)
end in a moment, are rare and change a record only: the row of the dock already says that they were done, and there is nothing true to
draw of them that the row does not say. A picture draws only what the application knows (the plugin, the version, the scope, the
status, the last line, the error, and the tasks that wait and ended), shows no stage and no percentage for a task that has none, and
adds no word.

The mapping is data, and giving a function another picture is the change of one entry. `scene.OperationFamilies`
(`mygo/core/scene/family.go`) says the family of each operation: all fifteen are in it, those with no picture as `FamilyNone`, so that a
new operation of vfox that is in no list fails `TestEveryOperationOfVfoxHasAFamily`. `picture.FamilyModes` (`mygo/ui/picture/families.go`)
says the picture of each family. The web interface has both tables in `mygo/web/src/family.ts`, which `family_web_test.go` of the two
packages and `family.test.ts` hold to the Go ones, so that a test fails where one of the three was forgotten. Nothing else names an
operation or a picture: the hosts pass on the family.

**Which picture is shown** (`scene.Choose`; `choosePicture` in `family.ts`): the family of the task that runs (an installation before a
task of another kind, and of several that run the one that was started last); else the family of the task that ended last (by the time
that the parcels say they ended at, and by the task numbers where one of two says none or both say the same: the task that was started
first may end last, as the tasks of other environments run beside each other), each family counted by the parcel that it shows; else the
installations that wait; else the first task of another kind that
waits; else none. A task of an operation that has no picture, or that this version does not know, is none of these. As the family changes,
the picture changes: the new one comes in rising 24 dp into the place of the one that went, on the default spatial spring (at once with
less motion); the picture that a page is made with is in its place from the first frame; and the work of the same family stays in its
picture, which remembers it (each picture has an element of its own, keyed `activity conveyor`, `activity orbit`, and so on). The
stages under the conveyor (`picture.Stages`) are those of an installation and of no other task, which a test of each host holds (that
of the web interface is `pictures.test.ts`).

**What a scene agent may rely on.** A picture of a function is drawn by `picture.Activity` from an `ActivitySpec` (`activity.go`), which
gives it:

- `Pipeline`, the parcels of its family and no others, as the conveyor gets them: `Current`, the one that runs and was started last;
  `Queue`, the others that run or wait, the oldest first; and `Ended`, the three latest that ended, the newest first.
  `Pipeline.Shown()` is the parcel to show: the one that runs, or else the one that ended last.
- In each parcel, `Task` (the numbers grow), `Environment`, `Operation` (the name that a task gives it, such as `use` or `addPlugin`;
  empty for an installation), `Sdk` and `Version` (what it acts on: the plugin is the `Sdk` where it works on one, and there is neither
  where it works on all of them), `Target` (the folder that a migration moves the versions to), `Scope` (where a `use` or an `unuse`
  acts: `global` for the version of the user and `project` for that of a folder, and empty where the computer did not say or the task is
  of another kind), `Status` (`queued`, `running`, `succeeded`, `failed` or `cancelled`), `Ended` (when the task ended, in milliseconds
  since the epoch; zero for a task that has not ended and where the computer did not say), `Line` (the last line that vfox printed) and
  `Error` (what vfox said of a failure).
- No `Stage` and no `Progress`: only an installation has stages and a download that comes along, and vfox says no more than a line or two
  of the other tasks, at their end. A picture of another function **shows no stage and no percentage that it was not told**: it moves
  while the task runs, and shows what became of it.
- `Title(parcel)`, the name of a task in the words of the list of the tasks (`Use go@1.24`, `Move installed versions to /data/sdks`),
  and `Status.Of(status)`, how it stands in them. They are what a picture says in words, with `Description`, which names it for assistive
  technology (`picture.Says`). **A picture adds no word to the interface**, whose censuses count them: one that needs a word takes a
  word that the application has.
- The clock of the picture (`kit.Awake`), as every picture has it: awake as it appears, as its state changes, while a task runs and as
  it is touched, and then for the tail; at rest it asks for **no frame**; with less motion it is in its composition at once. A frame
  allocates nothing, and the budgets and the memory notes of the other pictures hold. It is right in the light, the dark and a tinted
  theme, and the web interface draws it with the same numbers, which a test holds to the desktop's, as the loom's and the locks' are.

The pictures read what their function has and no more. The orbit, which is the picture of the use, reads the operation, the plugin, the
version (only through the title that it is given), the status and the scope of the parcel, and the plugin and the status of the tasks that waited and ended;
the locks, which are the picture of the migration, read the status, the target and the error of the parcel and the tasks that wait; the loom, which is
the picture of the plugins, reads the operation, the plugin and the status of the parcel, that vfox said a line (not what it said) and the tasks that wait; the
rhythm, which is the picture of the removal of a version, reads the plugin, the version and the status of the parcel, the last line that vfox said and its error,
and the plugin, the version and the status of those that waited and ended; and none of them reads any of the words of the stages.

**Old and new together.** `Scene.Pipeline` holds the installations alone, as it did, and the rivers of the map read it only; the other
tasks that have a picture are in `Scene.Doing`, a pipeline that is left out of the JSON where it is empty
([the scene](remote-protocol.md#scene)). A phone or a web page that does not know `doing` ignores it and draws the installations on the
conveyor; one that knows it, with a computer that does not send it, draws the same. A parcel of an operation that this version does not
know is left out of every picture. The choice that was kept before is retired, and read by nobody: the setting `activityView` is
dropped and never written ([the settings](architecture.md#settings)), the phone ignores the `activity` of its `overview-view.json` and
drops it as it saves, and the web page removes the key `vfox-plus-activity-view` from the browser.

### The orbit

The orbit is the picture of the family of the `use`, which switches the **version in use** of a plugin. The middle of its sky is a sun, the
*seat* of the version that is in use, and the ring round it is where the other versions are, each a bead that carries nothing but
that it is one. The task is the bead that carries its plugin: its shape, its colours and its initial. It waits on the ring, goes round
it while the task runs (with a route of light that marches from it to the seat), and when the task ends it **trades places** with what is
in the seat, along two arcs. A `use` that succeeded puts the bead in the seat, and what was there goes out to the ring; an `unuse` that
succeeded gives the seat up, so that the bead drifts out onto the ring and a calm shape, the *seed*, is left in it. A task that failed
or was cancelled leaves the seat as it was: a `use` that failed throws its bead at the seat and back, the middle shakes, and a broken
ring in the colour of the error stays round it; a cancelled one dims to the colours of a surface. Where the task acted reads in the sky
once the bead has the seat: for the user a wide ring of beads round the whole picture, for one folder four corners and a folder's tab
round the seat, and while the task has not made it so (it runs, failed or was cancelled) the same, dashed, as a ghost.

| State | What the picture is |
| --- | --- |
| Nothing installed | the seed in the seat, with a halo of 24 beads that shimmer, in the whole sky |
| Waits | the bead of the task that waits is on the ring, and pulses; the others that wait go round the track |
| `use` runs | the bead goes round the ring and gathers itself, a route of light marches from it to the seat, and the ring is lit as it passes |
| `use` succeeded | the bead crosses along an arc and locks into the seat with a flare; the seat has the corona of a sun, the whole sky blooms, and the scope spreads |
| `unuse` runs | the bead is in the seat, and its place on the ring, to which it will go, is a dashed ghost |
| `unuse` succeeded | the bead gives the seat up and drifts onto the ring, and the seed is left in the seat |
| Failed | the bead lunges at the seat and is thrown back, the middle shakes, and a ring of the colour of the error is broken round it |
| Cancelled | the bead is dimmed |

**It draws what the parcel says and nothing else.** It takes the `Operation`, the `Sdk`, the `Version`, the `Status` and the `Scope` of the
task (`global` for the version of the user and `project` for that of a folder, in a `use` and an `unuse`; see
[the scene](remote-protocol.md#scene)), the tasks that wait and the tasks that ended before. The plugin is the shape, the colours and the
initial of the bead, the operation is the way that the bead trades, the status is what became of it, and the scope is where it acted.
The version is written in the name under the ring (`Title(parcel)`, then `·` and how the task stands, in the words of the list of the tasks) and nowhere
else. **It draws no progress and no stage**, which vfox does not report for these tasks, and it does not read the `Line`, the `Error`,
the environment, the folder or the number of the task: two parcels that differ only in one of those are the same picture, pixel for pixel,
and two that differ in one of the others are two (`TestTheOrbitDrawsWhatTheTaskSaysAndNothingElse`). What it writes is the initials of the
plugins, the name of the task and how many wait, and no word of its own, so that the census of the screens is untouched
(`TestTheOrbitWritesOnlyWhatItWasGiven`); a task that has no version is not given one (`TestATaskWithNoVersionIsNotGivenOne`). The state of a
task reads at a glance: of the eleven states in the tests, awake, in the light and the dark, no two are fewer than 1,200 pixels apart, and
those that differ only in the scope no fewer than 700 (`TestTheStatesOfTheOrbitDifferAtAGlance`).

**The arrival is an event of the whole sky.** A version that came in locks in 0.3 s after the end of the task, with a flare of light (0.5 s)
and a cross of rays on the seat; the light of the whole sky blooms for about four tenths of a second, on a spring of its own (it rises on
the default effects spring, holds, and falls on the slow one; 0.55 s in all: a veil over the whole picture for the user, the glow of the
seat and two more across the picture); a ring of 96 beads spreads from the seat and eighteen pieces of light are thrown across the picture,
turning as they go (1.1 s); the scope spreads from the seat to where it rests, on the slow spatial spring; the middle shakes if a task failed
(0.6 s); and the moons are kicked off their rings and come home. It is scaled to the picture and to the scope: for the user it reaches
across most of a wide picture, for one folder it is round the seat, and for an `unuse`, which lets go, it is the weaker event
(0.55 of the strength; `TestTheArrivalIsABloomOfTheWholeSkyScaledToTheScope`). A task that is over when the picture first sees it plays none
of it, and what a task plays at its end leaves the picture that a task has that was over from the start, pixel for pixel
(`TestTheEndOfATaskRestsAsATaskThatWasAlreadyOver`); with less motion the end is that picture at once.

**Light and depth.** The sky has three planes: far (the nebula, the clouds behind the ring and the far stars), the plane of the ring, and
near (the rings of the sky, the moons, the clouds in front and the near stars), spread across a wide picture and not gathered at its middle
(`TestTheSidesOfAWidePictureAreSkyToo`, at 1280 dp, and at 360). Everything is lit from above and the left: each bead has a rim on the side
of the light, and the bead of the task and the seat have a soft shadow and a highlight, which the light of the pointer turns. Which
scheme a picture is in is read from its ground (`orbitDark`, `isDark`), so that it is right in a tinted scheme too. In a dark one the lights
are the colours and the stars are light; in a light one the lights are the pastels of the colours (`primaryFixedDim` and the containers, which stay
clean on a light ground where the colours themselves go muddy) and the stars have white cores in a coloured halo, so that they do not read as
dust (`TestTheStarsOfALightSkyHaveWhiteCores`). The picture at rest is more than a ring: a sky with its clouds, stars, dust, rings and moons, wide or
narrow (`TestThePictureAtRestIsMoreThanARing`).

**Nineteen kinds of detail**, each on a phase of its own and at a pace of its own. A kind moves as `amplitude · energy · sin(phase · rate + offset)`
or the like, so that at an energy of 0 it is where it was composed, and what happens once has a spring of its own. A test leaves them out one at
a time (`OrbitLeaveOut` on the desktop, `leaveOut` in the web interface) and sees what each adds and what moves by it:

| Kind | What it is | How it moves |
| --- | --- | --- |
| `nebula` | the two lights behind the ring, in the colour of what became of the task (primary while it runs, tertiary where it came through, error where it failed, outline where it was cancelled) | they swell with the pulse of the seat |
| `pointer` | the light of the pointer on the ground | it follows the mass of the pointer, as near as the pointer is |
| `clouds` | nine clouds of light that spread the sky across the width, six behind the ring and three in front | each drifts at a pace of its own |
| `stars` | 46 stars at three depths (24, 14 and 8), the same in every picture | they twinkle, each on its own phase, drift on small ellipses, and move against the pointer, the nearer the more |
| `glints` | a cross on each of the brightest stars | it flares as the star twinkles |
| `dust` | three rings of specks (44, 30 and 46), half of each behind the ring and half in front | each ring sways, and each speck shimmers on its own phase |
| `rings` | three beaded rings of the sky (56, 80 and 104 beads, with a larger lamp at every eighth), ellipses that spread with the width of the picture | they shimmer, and drift |
| `moons` | three moons, one on each ring, each in a shape of the library (a cookie, a clover, a pentagon) | they go round their rings, are drawn along them by the pointer, are kicked off by a version that came in and come home on a spring |
| `beads` | the ring of 96 small beads, and the ten beads of the other versions on it | they sway along the ring and across it, lean to the pointer, and are lit as the bead of the task passes |
| `track` | the dotted track of 40 beads that the tasks that wait go round | a light runs along it |
| `satellites` | up to four of the tasks that wait, each the avatar of its plugin | they swing along the track and bob, the nearer ones larger |
| `echoes` | up to three of the tasks that ended before, small on the first ring of the sky, in the colour of what became of them | they drift on their places |
| `traveller` | the bead of the task, and its route of light to the seat | it goes round the ring and gathers itself while the task runs, and crosses at its end |
| `scope` | where the task acted | it spreads from the seat |
| `flare` | the light on the seat and the cross of rays as the bead locks into it | it flares and falls |
| `bloom` | the bloom of the whole sky: its light, its ring of beads and its pieces | it rises, holds and falls |
| `halo` | the highlights of the seat and of the bead | they pulse |
| `corona` | the light of the sun round the bead that has the seat: a ring of rays of dots | it turns slowly while the picture is awake |
| `seed` | the calm shape in the seat where no bead has it, with a halo of 24 beads | the halo shimmers |

The seat breathes besides (`kit.Breath`), and the bead and the seed swell at a press. Nothing is a linear ease: every spring is of the motion
scheme of the toolkit (`kit.Expressive`, `SPRINGS` in the web interface), and what comes and goes by itself is a sine of the phase.

**The pointer** is a mass, not a point. The sky of the picture follows where it is on the slow spatial spring, so that its mass comes a
little late and goes a little past, and how near it is rises and falls on the default spatial spring. Where it is near, and as far as the
picture is awake, the stars move against it by their depth and are drawn to it, as are the specks of dust, the moons and the tasks that
wait; the beads lean towards it and the light that falls on each bead and on the seat turns to it, and the seat leans to it
(`TestTheSeatLeansToThePointer`); and it is a light on the ground. A press does something that is seen: a ring of light spreads from where it
landed, with six sparks ahead of it, and the seat swells by a tenth and settles on the fast spatial spring (`TestAPressOnTheOrbitMakesAShockThatEnds`).
All of it is multiplied by the energy: none of it is there once the tail is over, and where the sky remembers that the pointer was shows in nothing at rest.

The desktop and the phone app are told where the pointer is by `trackOrbit` (`orbit_sky.go`), which is the `OnPointerMove` of the element of the picture
and nothing else, so that a finger that presses the picture still scrolls the page. Until an element is tracked the mass of the pointer is at the
middle of the ring, and the sky knows only that the pointer is over the picture or presses it (`Painter.Hovered` and `Pressed`). The web interface
listens to the pointer events of the canvas (`OrbitSky.watch`), which asks nothing of the element, and listens to nothing where there is no canvas, as in a
test. A sky lives as long as the clock of its picture and is let go of with it (`TestTheSkiesAreLetGoOfWithTheirClocks`).

**One picture in the three clients.** The code is `mygo/ui/picture/orbit*.go` and `mygo/web/src/orbit-*.ts`. The stars and the dust are placed by the
generator that the pictures share (`seeded`, with the seeds 2718 and 3141), and the tables, the places, the times, the springs, the story of the bead
and who is in the picture are the same numbers on both sides: `TestTheNumbersOfTheOrbitAreThoseOfTheWebInterface` and `orbit-golden.test.ts` hold
64 lists of them to one another, number for number.

**What the tests hold**, besides the budgets above and the tests of every picture:

- the orbit at rest is the same, pixel for pixel, whatever touched it and wherever the sky knows that the pointer was
  (`TestTheOrbitAtRestIsTheSameWhateverTouchedItAndWhere`; the web interface compares the calls that it makes of a canvas, in
  `orbit-draw.test.ts`), and with less motion nothing moves whatever the pointer does (`TestTheOrbitStandsStillWhereMotionIsReduced`);
- it asks for no frame once its tail is over (`TestTheOrbitAsksForNoFrameAfterItsTail`), and what a task plays as it ends is over within it
  (`TestWhatTheOrbitPlaysAtTheEndOfATaskIsOverWithinTheTail`);
- the pointer shows in the picture near it (`TestThePointerShapesWhatIsNearTheOrbit`);
- a failure throws the bead back and shakes the middle, and a cancellation only dims it (`TestAFailureThrowsTheBeadBackAndACancellationDimsIt`);
- each of the nineteen kinds adds to the picture and, but for the light of the pointer, moves in it on its own
  (`TestTheOrbitHasTenKindsOfDetailThatMoveOnTheirOwn`);
- the name under the ring has a contrast of 4.5 with what is behind it in the light, the dark and a tinted theme, at 1280 and 360 dp
  wide (`TestTheNameUnderTheOrbitStaysLegible`), and the tasks that wait are not hidden behind the beads (`TestTheTasksThatWaitAreNotHiddenBehindTheBeads`);
- a canvas takes what the orbit asks of it: stops between 0 and 1, radii that are not negative (`orbit-draw.test.ts`).

**Looking at it.** From `mygo`, `VFOX_PLUS_ORBIT_SHEETS=DIR go test ./ui/picture -run TestOrbitContactSheetOfTheStates` writes contact sheets of the orbit in
each state at five moments of its life (as it appears, awake, later, under the pointer, as the pointer leaves it), in the light, the dark and a tinted theme,
wide and narrow (`VFOX_PLUS_ORBIT_FULL=1` at 1280 × 800); `VFOX_PLUS_ORBIT_ONLY=idle,done` and `VFOX_PLUS_ORBIT_MOMENTS=awake,touched` choose the cells, which
are larger to the eye the fewer they are. `VFOX_PLUS_ORBIT_SHEETS=DIR VFOX_PLUS_ORBIT_EVENTS=use,project,unuse,failed,cancelled go test ./ui/picture -run TestOrbitContactSheetOfTheEvents`
writes what happens once, moment by moment. A test of the orbit that fails on a picture writes the pictures that it compared to the same directory.

## Components

Buttons, filter chips, switches and the segments of button groups and split buttons are drawn 40 or 32 dp high and
take the pointer over 48 dp, centred on them, without taking that room in the layout, as icon buttons do.

| Component | Specification | mygo |
| --- | --- | --- |
| Navigation rail (collapsed 96 dp, expanded 240 dp, with menu button) | [Navigation rail](https://m3.material.io/components/navigation-rail) | `NavRail` in `ui/kit/nav.go` |
| Navigation bar (compact windows) | [Navigation bar](https://m3.material.io/components/navigation-bar) | `NavBar` in `ui/kit/nav.go` |
| Connected button group (single selection) | [Button groups](https://m3.material.io/components/button-groups) | `ButtonGroup` in `ui/kit/group.go` |
| Split button | [Split button](https://m3.material.io/components/split-button) | `Button` in `ui/kit/button.go` |
| Icon buttons (expressive sizes and shapes) | [Icon buttons](https://m3.material.io/components/icon-buttons) | `IconButton` in `ui/kit/button.go` |
| Common buttons with pressed shape morph | [Buttons](https://m3.material.io/components/buttons) | `Button` in `ui/kit/button.go` |
| Loading indicator (contained and uncontained) | [Loading indicator](https://m3.material.io/components/loading-indicator) | `LoadingIndicator` in `ui/kit/loading.go` |
| Wavy linear progress indicator (determinate and indeterminate) | [Progress indicators](https://m3.material.io/components/progress-indicators) | `WavyProgress` in `ui/kit/loading.go` |
| Segmented lists, with items of a tone for what is wrong | [Lists](https://m3.material.io/components/lists) | `ListGroup`, `ListItem`, `Tone` in `ui/kit/list.go` |
| Section titles | [Typography](https://m3.material.io/styles/typography/overview) | `SectionHeader` in `ui/kit/parts.go` |
| Badge of a severity on an avatar | [Badges](https://m3.material.io/components/badges) | `Badge`, `Severity` in `ui/kit/avatar.go` |
| Filter chips | [Chips](https://m3.material.io/components/chips) | `FilterChip` in `ui/kit/chip.go` |
| Search bar, cards, dialogs, menus, snack bars, switches, text fields | Material 3 | `SearchBar`, `Card`, `Menu`, dialogs and snack bars in `ui/kit`, themed in `ui/kit/theme.go` |
| [Task dock](#task-dock) | [Cards](https://m3.material.io/components/cards) | `TaskDock` in `ui/kit/dock.go` |
| [Environment](ui-spec.md#environments) switcher and items, with a health mark | [Navigation rail](https://m3.material.io/components/navigation-rail), [Lists](https://m3.material.io/components/lists) | `NavSwitcher` in `ui/kit/nav.go`, `ContextItem` in `ui/kit/context.go` |

The web interface draws them in CSS (`mygo/web/src/theme.css`) with the same radii, colours and
springs: segmented lists (`.list`), the settings among them, a connected button group for every
choice of one (`.seg`, which goes on to a second line where it has no room, and `.connected`), the
switch of Material 3 (`.switch`, with a check on its thumb while it is on), and its dialogs, which
are sheets at the foot of a narrow window and make the page behind them
[`inert`](ui-spec.md#accessibility). Its sizes of text are in `rem`, which follows the font size of
the browser, and what has a room that does not grow with it, as above under *Larger text*, is
capped at 130 % with `min()`.

The switcher of the rail is a surface (`surfaceContainerHighest`, large corners) under the menu
button: collapsed, a square of 56 dp with the icon over the name; expanded, a bar with the icon, the
name, a line on the state and the sign of a choice, and the one fades into the other as the rail
grows. A health mark sits at the top end of its icon: a dot in `primary` for what works, an outlined
dot for what does not run, and a warning sign for a limit or an error sign for a failure, both in
`error`. The state of an item is written in `error` where it failed, and after a warning sign where
it has a limit. The badge of the environment that the pages show is filled with
`primaryContainer`.

**The first action.** Of the buttons that the rows of a section offer to put right what needs attention, one is the
filled button, the one that matters most, and the others are tonal. On the overview it is *Install* of the first
project that misses versions, which the section lists first, or else the first button of the findings; a section has
no second filled button (`attentionSection` in `mygo/ui/overview.go`).

### The pages of the gateway

Besides the interface, the gateway serves a few pages of its own ([what they say](ui-spec.md#pages-of-the-gateway)): they pair a
browser, compare a fingerprint and say what was refused. They are server-rendered forms, and a person who pairs a browser sees them before
anything else, so they are drawn in this system, from `mygo/gateway/pages.css`, and not in the style of the browser.

- **Colour.** The 48 roles of the scheme of the default seed, as literal `--m3-*` variables: the light roles in `:root`, and the dark ones
  in `@media (prefers-color-scheme: dark)`. They follow the colour scheme that the browser prefers, since a page that is served with no
  script cannot read the scheme of the application. `TestTheColoursOfThePagesAreTheSchemeOfTheSeed` in `mygo/gateway` fails when they are not
  the roles that `mygo/ui/mcu` computes (the test that the interface has, for its own table), `TestThePagesColourOnlyWithTheRolesOfTheScheme` when
  the style writes a colour of its own, and `TestTheThemeColourOfThePagesIsTheSurface` when the colour that a phone draws around the
  page (`theme-color`) is not the `surface` of the scheme.
- **Components.** The ones of the interface, by its rules: the page is on a pane of 28 dp from 600 dp wide (on the surface itself
  below), with segmented lists (20 dp outer corners, 4 dp between rows) whose rows are led by an icon tile; buttons are fully round and pinch to 8 dp
  while pressed (filled `primary` for the one action of a page, tonal for the others, outlined for a way back, text-coloured `error` on an outline for
  the action of a row that asks first, filled `error` for the one that confirms a loss); the language is a connected button group; a text field
  is as in the settings; a fingerprint or a link is in a command box with a button that copies; what went wrong is a banner of `errorContainer`;
  the icon of a page stands on a large shape, in `secondaryContainer`, `primaryContainer` for what is well and `errorContainer` for what is not. The shapes are
  those of the avatars, and `TestTheShapesOfThePagesAreTheShapesOfTheAvatars` fails when one is not the shape that `ui/shapes` makes.
  The row that folds the form that pairs again is a `details` element, which opens on the default spatial spring where the browser can animate it.
- **Type and motion.** Sizes are those of the type scale, in `rem` (`TestTheTextOfThePagesIsInTheSizesOfTheTypeScale`), and the springs are the six of the
  interface (`TestTheSpringsOfThePagesAreTheExpressiveSprings` recomputes them from `kit.Expressive`, and `TestThePagesMoveOnTheirSprings` fails
  for a duration or a curve of its own). The pages stand still when the browser asks for less motion.
- **Icons.** Material Symbols Rounded, the symbols that `shared/icons.json` names, inlined as a sprite (`pages.svg`) so that a page asks for
  nothing: `TestTheIconsOfThePagesAreThoseOfTheIconSet` compares each with the set that `vfxtool prepare` cuts, and sees that every icon that a page
  names is in the sprite and none is there that nothing names. The mark at the head of every page is the favicon of
  [the application icon](#application-icon).
- **Accessibility.** One language to a page, set in `lang`, and what is in another (the name of the other language, what a system said) marked as such.
  A visible ring for the keyboard focus, targets of 40 dp at least, and contrast that holds in both themes
  (`TestTheTextOfThePagesIsReadableInBothThemes` takes the pairs of roles that the style draws; the census of the web interface, `audit.js`,
  finds no text under it and nothing wider than the window or cut short in any page, at 360 and at 1000 px). A page needs no script:
  the only one it has shows the buttons that copy, and its policy allows it by a nonce.

### Task dock

The [dock](ui-spec.md#task-dock) of the work that runs is a card of `surfaceContainerHigh` with large increased
corners (20 dp), under the page, and above the navigation bar of a narrow window. It is one card for a task that
runs, fails and succeeds, which moves as [the tasks and the dock](#the-tasks-and-the-dock) says.

- While tasks run: the mark of 32 dp (the shape of the stage in a ring that fills, [the parts of a task](#the-tasks-and-the-dock)),
  the title in `titleSmall`, the state in `bodySmall` (`onSurfaceVariant`) with the counts of the other tasks, which roll, the
  buttons at its end, an icon button that cancels and a text button, and under them the stages of an installation and the
  wave of its progress.
- A failure: the mark with its exclamation mark in `errorContainer`, and its message in `error`, an excerpt of at most two
  lines, which the list of the tasks has in full.
- A task that succeeded: its mark with the check, ringing it, its title and *Done*, for 1.4 s, and then the card folds away.
- The buttons go under the text where both do not fit, and snack bars sit above the dock (`kit.Env.Dock`).
  Snack bars and dialogs are drawn over the whole window and keep clear of what the system covers of it,
  such as the bars, the cutout and the keyboard of a phone; the scrim of a dialog covers the window.
- The census takes it as fixed at the foot of the page, as the navigation bar is: a page ends above it.

### Phone app

The phone app is a native mygo application (`mygo/phone`). It builds its screens
from the components of `ui/kit`, the same components as the desktop application,
in the same theme (seed colour `#F28C1B`). It shows no web page: it talks to the
server for other devices through its API, and its screens follow the web interface
(the overview, projects, toolchain and settings destinations, the task dock, and the pairing screen). Its
tabs, its pairing screen, a card that is held and a list that is pulled move as
[the chrome of the phone app](#the-chrome-of-the-phone-app) says. Its
build and signing are in [packaging-android.md](packaging-android.md).

### Wavy progress indicator

- Track and active indicator: 4 dp thick, rounded ends; a 4 dp gap between them.
- Active indicator colour `primary`, track `secondaryContainer`.
- The wave has an amplitude of 3 dp and travels one wavelength per second. Its
  wavelength is 40 dp when determinate and 20 dp when indeterminate.
- Determinate: the wave flattens below 10 % and above 95 %, and a 2 dp stop
  indicator marks the end of the track.
- The amplitude eases in from flat as the indicator comes, on the default effects
  spring, so that the wave swells and does not appear.
- A task does not use this indicator: it draws a wave of its own, whose amplitude and speed follow its progress, with a
  bead at its head ([the tasks and the dock](#the-tasks-and-the-dock)).

### Filter chip

- 32 dp high, 12 dp padding, label `labelLarge`. Off: an 8 dp pill with a 1 dp
  `outlineVariant` outline and `onSurfaceVariant` content. On: a
  `secondaryContainer` pill with `onSecondaryContainer` content, no outline, a
  check mark in front.
- The chip morphs with the fast spatial spring when its state changes: the
  corners grow from 8 dp to the full height as the filter comes on, the outline
  fades out, the fill fades in, and a check mark of 18 dp slides in by widening
  the chip, clipped to the room that it takes (no layer: the label glides to its
  place and never goes past it); while the chip is pressed its corners pinch to
  4 dp, and a ripple spreads from the press (see [surfaces](#surfaces)).
- A row of chips wraps; the chips of one row are alternatives. The web interface
  draws the same chip in CSS (`.chip`), with the same radii and the same spring
  (`--sp-fast-spatial`).

### Loading indicator

- 48 dp by default; the active indicator is 38/48 of the size.
- Uncontained: `primary`. Contained: `onPrimaryContainer` on a
  `primaryContainer` circle.
- The shape grows from 0.4 of its size as the indicator comes, on the default
  spatial spring.

## Icons

Icons are [Material Symbols](https://fonts.google.com/icons), **Rounded** style,
at weight 400, grade 0 and optical size 24: the icon of the selected navigation
destination is filled (`FILL` 1) and the others are outlined (`FILL` 0). The
icons and their meanings are listed in
[`shared/icons.json`](../../../shared/icons.json), which also pins where they come
from: the npm package
[`@iconify-json/material-symbols`](https://www.npmjs.com/package/@iconify-json/material-symbols)
(Apache-2.0, 1.3 MB; its version and the SHA-512 of its tarball). `vfxtool prepare`
downloads it once into the cache, checks it and cuts the SVGs of the symbols in use
out of it, `SYMBOL.svg` outlined and `SYMBOL-fill.svg` filled, so that no icon is
committed. mygo draws an SVG in the colour of the text (`ui.Icon`), so the
application carries no icon font; the fill that the navigation and the buttons
animate is the cross-fade of the outlined and the filled icon, and the SVGs
(about 1.1 KB for each symbol, both forms) are parsed when an icon is first drawn.

The phone app draws the same symbols from the same SVGs: its build embeds the icons that
`shared/icons.json` names, as the desktop application does, and `ui/kit` draws them in the colour
of the text. Nothing is added for the phone app. Its launcher icon has another source, drawn by
`vfxtool appicon` ([Application icon](#application-icon)).

The web interface inlines the symbols that it draws, as `<symbol>`s of `mygo/web/index.html` with the paths of the same
SVGs, which a test of the gateway holds them to (`mygo/gateway/pages_design_test.go`): an icon that it draws is listed in
`shared/icons.json` too.

### Application icon

The application icon is the fox of the vfox logo, redrawn in the Material 3
Expressive shape language
([`shared/packaging/linux/dev.vfox.VfoxPlus.svg`](../../../shared/packaging/linux/dev.vfox.VfoxPlus.svg)).

- **Character.** The same fox as the avatar of the version-fox organisation:
  an orange face with cream cheeks that form a "V", cream inner ears, a dark
  nose and round dark eyes with a highlight. It has no outline, and its corners
  are rounded with large radii, like the shapes of the library. The two ears and
  the two cheek tufts make a silhouette that is still a fox at 16 px.
- **Plate and halo.** An indigo plate, the colour opposite the fur, and behind the
  fox the 9-sided cookie of the shape library as a soft halo.
- **Colour.** Fur `#FFB63F` to `#FF8419` (top to bottom), cheeks `#FFFFFF` to
  `#FFE7CB`, inner ears `#FFE3C4`, eyes and nose `#17123F`; plate `#5444E4` to
  `#1B1268` (top left to bottom right); halo white at 12 % to 3 %.
- **Legibility.** One large, simple shape without text. Measured on the drawing,
  the fur is at least 3.2:1 against what is behind it (WCAG asks 3:1 for
  graphics), the cheeks at least 5.9:1, and the eyes against the fur at least
  7.1:1. The fox is two thirds of the plate on the desktop, and on Android it
  stays inside the 66 dp safe zone of the adaptive icon, so that circle, squircle and
  rounded square masks show it whole.

One drawing serves every platform:

| Platform | Files | Notes |
| --- | --- | --- |
| Linux | [`shared/packaging/linux/dev.vfox.VfoxPlus.svg`](../../../shared/packaging/linux/dev.vfox.VfoxPlus.svg) | The master, on a squircle plate. `vfxtool build-deb` installs it as the scalable icon. The AppStream metadata next to it names the colours that software centres put behind the icon: `#FFDCC1` for the light and `#6B3B04` for the dark theme, the primary containers of the colour scheme of the vfox orange (the `--m3-primary-container` of the web interface). |
| Android launcher | `icon.png` and `icon-foreground.png` in `mygo/phone/resources`, written by `vfxtool appicon mygo/phone/resources` and named by [`mygo/phone/mygo.json`](../../../mygo/phone/mygo.json) | The launcher icon, and the adaptive icon of Android 8.0 and later: the foreground is the full-bleed plate with the halo and the fox, and the background `#1B1268` shows where a launcher moves the foreground. The adaptive icon has no monochrome layer: `mygo.json` names only the foreground and the background. |
| Windows | `Assets/*.png` in the `.msix` | Drawn by `vfxtool build-msix` from the same paths ([`shared/tooling/internal/appicon`](../../../shared/tooling/internal/appicon)), because no image is committed. |
| Web interface | [`mygo/gateway/favicon.svg`](../../../mygo/gateway/favicon.svg) | The plate and the fox without the halo, and the fox larger, which still reads at 16 px. Every page of the gateway inlines it as a data URI (`favicon.go`), so that the pages make no request for an icon; the web interface shows it as the brand mark of its navigation rail, and its web app manifest names it as the icon of the installed application (an SVG icon of the size `any` is one that Chromium accepts for installing). |

The SVG is the master: the icons that `appicon` draws (the phone app's, and the Windows tiles) and the
favicon repeat its paths, and `go test` in `shared/tooling` (for `appicon`) and in `mygo/gateway` (for the
favicon) fails when they differ.
