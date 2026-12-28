# Memory use

> [简体中文](../../zh-CN/dev/memory.md)

Low memory use is a goal of the project (see [the architecture](architecture.md#memory)).
This page records what the application uses on Linux, measured the same way,
so that regressions show up. The numbers are a snapshot: the row is the median
of nine runs of the `measure` task of the sandbox, as the Home page reads
differently from run to run (below), and the same numbers are in
the Memory section of the [mygo README](implementation-mygo.md#memory).

## Results

In MB, for the application and all of its child processes together, in Docker on
Ubuntu 26.04 with Xvfb (1280 × 800, no GPU), on 2026-12-10. "Home" is the
[overview](ui-spec.md#overview), which the application opens with, and "Versions" is
the page of Node.js in the toolchain with its 877 versions to download listed.

These numbers were read while the water of the overview map still flowed for 6 s. The water now rests
once it has flowed in, so the window rests, and frees its spare frame, sooner. The Home page reads 46 to 47 MB of PSS in the
reports that CI posts on the pull request, against about 49 MB on main (identical runs vary by about 10 MB, so the samples
overlap); the sandbox table below has not been measured again.

| Implementation                   | Technology                                                        | Processes | Home PSS | Home RSS | Versions PSS | Versions RSS | The list adds (PSS) |
| -------------------------------- | ----------------------------------------------------------------- | --------: | -------: | -------: | -----------: | -----------: | ------------------: |
| [mygo](../../../mygo/README.md) | mygo 1.0.0-beta.14, Go 1.27.5, GTK 4 (purego), CPU renderer | 1 | 56 | 62 | 40 | 45 | −16 |

mygo (56 MB of PSS on the Home page, in one process) draws on the processor from a
Go executable of about 31 MB and loads GTK 4 from the system, with the libraries that GTK 4
links on Ubuntu 26.04 (a look at its mappings under Xvfb found 114 libraries, GStreamer, CUPS,
colord and Vulkan among them, the larger ones a few hundred KB of PSS each, whether the
application uses them or not). The application keeps mapped the pages of those files that it
runs, and takes the others out of its mappings once its window has started up and each time
the window rests ([the pages that a start ran once](#the-pages-that-a-start-ran-once)): the
table counts what the process maps, and the files stay in the page cache of the system. The
Home page is read three seconds after it appears, by which time the water of its map has flowed in and
come to rest, and the heap of C that its frames used is trimmed once a second at most (see
[Motion and memory](#motion-and-memory)), which is why it reads differently from run to run:
54 to 58 MB of PSS in the nine runs, 58 in four of them. The list of versions, where nothing
moves, reads 16 MB less with its 877 versions (40 MB in eight of the nine runs, 41 in one): its frames
rest, the application unmaps the files once more, and it gives back what the frames left in
the heaps of Go and of C.

On mygo 1.0.0-beta.8, on 2026-12-09, the Home page read 55 MB and the list 40, and the same nine runs
of the build before those two changes (`42f39a7`), in the same session, read
98 MB of PSS on the Home page (92 to 99) and 83 MB with the list (110 and 95 MB of RSS). mygo
0.11.1 with GTK 3, which maps its files whole, read 65 and 62 MB of PSS (77 and 76 MB of RSS)
the same way, on 2026-12-02 and again on 2026-12-09 (at `93e8137`), from an executable of about
24 MB: counted alike, mygo 1.0 took 33 MB more on the Home page and 21 MB more with the list.
[Where that went](#where-the-memory-goes) was measured: 54 % of the difference was the heap of C
that the frames left, 23 % the larger executable and 24 % GTK 4 with its libraries. What mygo 1.0
reads now is below that of 0.11.1, but not for lack of those libraries: it maps less of
its files than 0.11.1 does.

The build that is measured is the end-to-end build: the release build with the inspector
of the native user interface and the automation plugin of mygo, which the measuring drives
it through. They take up to 1 MB of PSS, which the release build does not.

The phone app (`mygo/phone`) is not in this table: it runs on Android, where
`vfxtool measure-apk` measures it on an emulator, cold and paired (see
[The phone app](#the-phone-app)). Its numbers come from another system and another
method, so they are compared only with each other.

## The frame pool of mygo beta.14

From mygo 1.0.0-beta.14 the Linux renderer keeps the buffers of the frames that it draws in a pool (egoist/mygo#3687 and
egoist/mygo#3688): while a window animates, the frame that GTK shows plus one spare, which is the double buffer (1280 × 800 × 4 B,
about 4 MB), and `Surface.Idle` frees the spare once the window has drawn no frame for 2 seconds. The pool has no
setting, and the application cannot reach it (`Idle` is internal to mygo). On the Home page this read about 8 MB more
PSS than with beta.12. The increase is accepted as the baseline of the application (tracked in
[#277](https://github.com/version-fox/vfox-plus/issues/277); upstream egoist/mygo#4211, closed): the Home page reads
46 MB in CI against 41.5 MB on main (the medians of the samples below). The Home page is read 3 seconds after it appears, 0.3 to 0.4 s before the window rests, two seconds
after its last frame ([the Home page at the reading point](#the-home-page-at-the-reading-point)), so the spare may not have been freed yet. egoist/mygo#4212, merged after beta.14 and not yet released,
also frees a second spare that no frame took for 20 frames; re-measure when a release that has it is adopted.

The samples are the `memory-mygo` artifacts of CI (Home PSS, MB): on `main`, 45, 38, 37, 38, 45 and 49 (the runs of
[`69844a1`](https://github.com/version-fox/vfox-plus/commit/69844a1)); on beta.14, 45, 45, 46, 48, 49 and 46 (the
runs of #276, the last at `2807e05e`). Identical runs vary by about 10 MB, so the samples overlap. On one machine, nine
interleaved runs of each build with the same resources read 115 MB (beta.12) and 114 MB (beta.14) as medians, so the
increase is not seen there. A change of the Home PSS of 5 to 10 MB therefore needs the medians of several runs to
tell it from noise.

## Motion and memory

From version 0.8.0 the toolkit of the desktop, egoist/mygo, draws the children of a
transition in a layer of its own, and composites a page that changes as a full-window
image in every frame. Until 0.11.0 the layers stayed allocated after the transition
([egoist/mygo#2522](https://github.com/egoist/mygo/issues/2522)). In CI, measured
with one process, the Home page took 51 MB of PSS and the Versions page 59 MB with
toolkit 0.7.3, and 77 MB and 89 MB with toolkit 0.9.0 and its transitions. So the
desktop draws no transitions, whatever its animation setting says: besides the memory of
their layers while they run, each frame of one composites the window anew, which takes the
processor of a computer without a GPU 10 to 40 ms
([the design system](design-system.md#refresh-rate)). Its springs move
by default; its **Reduced** setting moves nothing, and so does **System** where the
desktop asks for less motion (see [the design system](design-system.md#motion)). The
table above and CI measure the default, in which the springs move.

The springs cost memory in two ways, which the application undoes:

- **Text drawn in many sizes.** The floating label of a text field changed its font
  size in every frame of its spring, 25 sizes in one move, and Cairo, Pango and
  fontconfig, which draw the text on Linux, and the glyph atlas of the toolkit keep
  what every size needs: a dialog with a field, opened a few times, left about 8 MB of
  C memory and 4 MB of Go heap behind. The label now moves in its two sizes, drawn at
  the larger one and scaled in between, which mygo draws at a few sizes on the way
  (see [the design system](design-system.md#motion)).
- **The heap that the frames grew.** The collector of Go runs when the heap grows,
  which a window at rest does not make it do. Two seconds after the last frame, as long
  as the toolkit waits to give back its own, the application frees it
  (`restAfterFrames`). A frame that only paints again without building the view, such as one of
  the water of the map, counts too: counting the views alone, the application freed the heap while the
  water still flowed, and the overview held about 4 MB more once it rested.

Every frame costs memory in one more way with mygo 1.0 on Linux: mygo copies the frame into a
texture of GTK 4 as large as the window (4 MB at 1280 × 820) and frees the texture of the frame
before. glibc's malloc keeps what is freed for what is allocated next, so it soon takes such blocks
from its heap rather than from the system, and keeps their room when they are freed, in the middle
of the heap, where nothing gives it back. With the window closed, the heap of C stayed at 11 MB for
3.3 MB in use under Xvfb, where mygo 0.11 with GTK 3 left 3.5 MB, and at 16 MB in a run of CI; how
large depended on the frames drawn before. The application tells glibc to give those pages back
(`malloc_trim`, `trimCHeap` in `mygo/ui`) where it gives the heap of Go back: two seconds after the
last frame, and two seconds after the window closed, with the paging out of its files. Under Xvfb,
five runs each before and after, the private memory with the window closed went from 28.2 MB to
19.8 MB, and the PSS with the versions of Node.js listed from 93 MB to 83 MB. A C library without
`malloc_trim`, such as musl, gives nothing back.

A window that draws for long holds more: the blocks of many frames lie in the heap one after the other — 11 to 23 MB of the
Home page in the runs of the sandbox, measured while the water of the map then flowed for as long as the map was open. The
water now flows in over 1.4 s, with no tail after that (the last quarter of a second lets go of it quickly) and rests until the
pointer or the keyboard comes to the map or a version installs, so the window of the overview has drawn its last frame 1.4 s after the page
appeared, before the two seconds come; what a person touches has the tail follow, as it did. While the window draws, the application still trims the heap of C at
most once a second as well (`trimWhileDrawing`, off the thread that draws), which costs about a millisecond of a processor in
the second that
`malloc_trim` takes, and the faults of the pages that the frames use again. In seven runs each, interleaved in one session,
it took the Home page from 96 to 92 MB of PSS, and from 71 to 63 MB with the pages of files unmapped
([Where the memory goes](#where-the-memory-goes)); the processor on the Home page, over 15 s, took 11.7 % of one before and
after.

Measured on 2026-11-27 on WSL2 under Xvfb (X11, 1280 × 800, no GPU) with the
end-to-end build and the fake vfox, the medians of five runs, in MB of PSS:

| Setting                                | Home | Versions | After five dialogs and every page |
| -------------------------------------- | ---: | -------: | --------------------------------: |
| Reduced                                |   51 |       56 |                                62 |
| System (it moves)                      |   51 |       56 |                                63 |
| System, before the two changes         |   51 |       58 |                                76 |

On the Wayland compositor of WSLg, GTK keeps more buffers while frames are drawn,
which the application cannot reach: in three runs, the list of versions took 79 MB
moving and 70 MB reduced, and after the dialogs 87 MB and 81 MB, where it took 99 MB
before the two changes. An idle window draws no frames in either setting. These
numbers come from other systems than the table above and are compared only with each
other.

The views that arrive and the pictures of the [overview](ui-spec.md#overview) would cost
more if they were drawn the obvious way:

- **A view that arrives** is moved into its place by a pose, or, where the processor draws the window, by its offset
  ([the design system](design-system.md#motion)), which draws no layer.
- **A line that moves** along a curve is bars laid along it, not a dashed path: a new
  path in every frame was a new mask of the glyph atlas, and at 2x the masks filled the
  atlas, so that every frame drew the whole window: about 55 ms for a map of 38 nodes
  (1000 × 420 dp, drawn in memory on the host above), where bars took about 3 ms.
- **Nothing as large as the map is a path.** The masks of paths that large grew the
  glyph atlas of the toolkit from 1 MB to 4 MB and more, which it keeps: with the links
  of the map as paths, the atlas of a window that showed the map and the conveyor grew to
  2048 × 2048 at 1x and 4096 × 4096 at 2x (900 to 1000 dp wide, drawn in memory).
- **The rivers of the map** are strings of discs on the processor of a computer, where a
  large turned shape costs many times as much as an upright one, and turned bars on a GPU
  and on phones, which keep what each frame draws and draw fewer shapes. While its water
  flows, a frame of the map takes about 5 ms at 1x and 15 ms at 2x (1000 × 420 dp, drawn
  in memory, 2026-11-30; the map before the rivers took 4.5 ms and 13 ms). While it is turned,
  the processor draws it with the turned shapes that it can do without left out or drawn as shapes
  that stand (no contour lines, no current, discs for the rivers that rest, polygons in rows for the pools:
  [Pictures](design-system.md#pictures)), which took 35 ms at 1x and 49 ms at 2x for this map and 80 ms and
  167 ms for the crowded one of every official plugin, and takes 9 and 10 ms, and 10 and 16 ms (the median of the
  medians of four runs of 120 frames of a drag, on a host that was busy, 2026-12-06); it asks for frames, 24 a second or more, only while
  the water flows. On the crowded map of every official plugin of vfox, a frame of the
  whole flow took about 37 ms on the processor (400 dp wide at 2x, under the pointer while
  a version installs), longer than there is between two of 30 frames a second. There only
  the front of an installation and the spinner of its version move now, about 2 ms a frame,
  and with nothing to install, the pointer on the map asks for no frame.
- **The life of the map** (its lanterns, glints, fireflies, clouds, tufts and the rings of a press: [Pictures](design-system.md#pictures)) is upright
  discs and rectangles, which the toolkit draws with no mask, and the islands that breathe are one path of a fixed place under one transform, moved in
  steps of a quarter of a dp: a path that moved or turned a little in each frame would be a new mask in each, which is what filled the atlas before.
  The pictures hold 2.5 to 3.0 MB over an empty window on a phone with it (`TestOnAPhoneThePicturesTakeNoLargeMasks`), and the map keeps no image
  of its own. It keeps its hashes, seeds, paths, lists and springs between frames, which a frame of the map would otherwise make again: the objects
  that a frame allocates fell from 1130 to 770, and from 1895 to 1480 for the crowded map, with the life drawn (800 and 1505 at the most in forty
  runs: the soft shade of the clouds is a radial gradient for each of its seven discs, which the toolkit makes with two objects, 42 for the clouds
  of a frame, which the crowded map on the processor does not draw, and the first time that a glyph or an icon is drawn the toolkit makes 3 to 23 more). The test counts the frames after five seconds that
  draw them all once, with the collector stopped, and asks the least and the 90th percentile to be within 8 objects and the most within 32.
- **The modes of the activity** draw what turns or grows through transforms, which takes
  no new masks of the atlas. The sky of the orbit (its stars, dust, clouds of light, rings and beads) is discs and
  gradients, which take none either, and the few shapes that move in it (the bead of the task, the seat, the moons
  and the initials) are filled at the origin at one size and moved by a transform, so that their masks are the same
  wherever they are, and are drawn the same where there are no masks (`TestThePicturesWithoutMasksLookAsThoseWithPaths`): a
  window of a phone with the map and the orbit holds 2.7 MB more than an empty one ([the orbit](design-system.md#the-orbit)).
- **The words that move** keep their size: mygo draws text under a scale at the size that
  it shows at, at eight sizes to an octave while the scale changes, each a font that Cairo
  keeps with its glyphs. As the nodes of the map grew out of nothing, their names, pills and
  initials were drawn at about twenty sizes each; now only what is filled grows, and the
  words fade in. The letters of the tasks that wait around the orbit keep their
  size while their shapes swell ([the lightweight mode](#what-the-lightweight-mode-holds)).
- **On phones and on a GPU** the atlas is held by the application and again as a
  texture (on an emulator too, which draws the phone app on the processor through the
  same renderer). There the conveyor draws its solids, the liquid of the parcel and the
  ring of the download as turned and sheared rectangles and bars, which take no mask. As
  paths, the faces of the conveyor grew the atlas of a window of a phone to 4096 × 4096,
  16 MB in each, and the links of the map alone to 2048 × 2048; the atlas stays at
  1024 × 1024 with either picture now. The conveyor of the rework (its room and light, its gears,
  its helper and its signs) keeps to that: its beams and cones of light are bands that are sheared
  rectangles, the shapes on the wall and the gears are rounded squares turned into them, the rings are bars,
  and what stays a mask is capped at a size that a window of a phone can hold: 36 units for the tile of the
  plugin on the label, 40 dp for a sign and 0.85 units for the helper. A mask taller than about 110 px in a frame
  with the others makes their rows overflow the page of the atlas, which doubles, and is kept; one tile of
  44 units made the conveyor alone 1.8 MB. A morph keeps only the outlines of its two ends and makes those
  between them in the frame, as steps made once would each be kept. So does anything that changes its size from frame to frame:
  the atlas takes a mask for each size that a shape or a glyph is drawn at and keeps it, so a sign that pops in as the room comes
  in, an icon that grows with it and the shapes on the wall that swell for a version that landed are drawn at their full size and
  scaled by a transform about their middle, which takes no new mask (the web interface, whose canvas has no atlas, scales their
  sizes). Grown through their sizes they made the conveyor 1.7 to 1.8 MB. The conveyor alone holds 1.0 to 1.1 MB more than an
  empty window on a phone (`TestTheConveyorOnAPhoneHoldsLittleMemory`, which allows 1.5 MB), and 2.9 to 3.0 MB with the map.
  On the processor of a computer the conveyor stays
  paths, whose masks it keeps between frames: as turned rectangles, a frame of the
  conveyor took four times as long (16 ms instead of 4 ms at 1x). A test holds the
  pictures drawn without masks to those drawn with paths, and another the heap of a
  window of a phone with the map and each mode of the activity to 6 MB more than an empty
  window (3.0 MB at most on 2026-12-24 with the conveyor of the second rework, 2.9 MB on 2026-12-23 with that of the first, and 2.5 MB at most on 2026-12-10, with mygo
  1.0.0-beta.10); before each window it
  lets the collector take back the one before, whose text system, atlas and all, a
  `Tester` of mygo hands to a later one. CI runs it without the race detector, which draws many
  times slower. On the emulator that CI uses (on the host
  above, 2026-11-30), paired with the computer of the pictures of the documentation and
  without an installation, the phone app held 58 MB of PSS, as much as before it had
  the pictures (58 MB), where with paths it held 65 MB (the medians of three runs each,
  alternating in one session of the emulator). While the overview showed the conveyor,
  it held 63 MB, where it held 78 MB with paths (one run each, in one session).

Measured on 2026-11-29 on the same host and display, alternating between a build with
the map and one without it, five runs each, the medians: the overview took 54 MB of PSS
with the map and 53 MB without it, and the list of versions 57 MB and 58 MB.

On 2026-11-30 on the same host under Xvfb (X11), alternating between the build with the watershed map and
the one before it, three runs each, the medians: 12 s after it appeared the overview held 59 MB of PSS, where
the earlier build held 55 MB; 3 s after it appeared, while the water of the map flows, it held 66 MB,
where the earlier build held 55 MB.

### Ambient motion and the memory

What the pictures of the overview move by themselves is awake on touch ([the design system](design-system.md#awake-on-touch)), and
the policy is the memory's as much as the processor's. A picture asks for frames only while it is touched and for its tail after
(2 s on the desktop, 3 s in the phone app), and as the page is shown for its entrance (1.4 s at the most), which has no tail after it, through the `Env.PaintsAgain` that the water of the map has always told the application
of, so the application takes them for what it already understands, the frames of a window that animates: the pool of buffers above
keeps its spare while they come, the heap that they grew is given back 2 seconds after the last (`restAfterFrames`), and the heap of C
is trimmed once a second while they are drawn (`trimWhileDrawing`) and again after the last. Once the tail is over the window is idle: no timer, no tick and
no goroutine keeps it from it, and a window that is hidden or in the background pauses the clocks, which asks for no frame at all.

Nothing is added to what the window holds. The clock is a few numbers that allocate nothing (`TestTheClockAllocatesNothing`); the
frames of a picture that is awake allocate no more than they did before it (`TestTheFramesOfAnAwakePictureAllocateNoMoreThanTheyDid`);
a picture at rest allocates nothing and holds no image (`TestAPictureAtRestAllocatesNothing`). The locks keep what answers a touch (the
56 springs of their reeds, birds, fish, lamps, gates, boats and water, and fourteen ripples) in a struct of fixed size, about a kilobyte (1,056 bytes), which is found by the clock
of the picture and let go of with it (`TestTheMemoryOfTheLocksIsLetGoOfWithThePicture`), and a frame of them makes no object for it
(`TestWhatAnswersTheTouchInTheLocksAllocatesNothing`). The loom keeps its own in a struct of about 8 KB (twenty-five springs, the paths of the seven shapes
of its weights, the paths of the plugins that its shuttle carries, the texts that it laid out and the names that it made of the plugins, each kept
within a bound), found by the clock and let go of with it (`TestTheMemoryOfTheLoomIsLetGoOfWithThePicture`); a frame of it makes 62 objects in the scene of the budget test and 78 at the most in
any of its states, which the toolkit makes for the icons, the paths and the glyphs, where its ceiling is 90, and 120 in the frames
that throw its celebration (one more for each of the 64 pieces, which are filled as paths that the loom keeps), and none at rest
(`TestTheFramesOfTheLoomAllocateNoMoreThanItsCeilingInAnyState`).
The rhythm keeps its own in a struct of a few KB (what each touch began, the phase at which a piece ended, the hits and the notes of a frame, the styles
of the texts that it laid out and the drawings of the icons of its five stories, each kept within a bound), found by the clock and let go of with it; a
frame of it makes at most 30 objects in any of its states, where its ceiling is 40 (it made 74 before it kept the styles and the icons), and none at rest
(`TestTheFramesOfTheRhythmAllocateNoMoreThanTheCeilingInEveryStateAndAtEveryEvent`).
What the Home page that CI reads 3 seconds
after it appears holds then depends on when the window draws its last frame: the entrance has no tail, and the window asks for its last
frame when the longest entrance of the page, that of the water of the map, is over, about 1.4 s after the page is shown
([the Home page at the reading point](#the-home-page-at-the-reading-point)). A scene that adds motion adds
it behind the clock, with a budget for the frame and a ceiling for its allocations, each kept by a test, and with an image only for as
long as the picture is awake, 1 MB at the most.

The overview moves as a page ([the design system](design-system.md#the-overview-and-the-page-of-the-notices)) and adds nothing to
what the window holds either. The mark of what has nothing to do (`calmMark`) is a path that each frame draws again from the one that it
keeps, and no image: a frame of the window at rest allocates nothing, and one in which the mark is awake allocates 3 times, which the
toolkit takes to fill the path (`TestTheCalmMarkAllocatesNothingPerFrameOfItsOwn`, on the desktop and on the phone); it is awake for the
entrance of 0.6 s and has no tail after it, so that the mark asks for its last frame about 0.6 s after the page is shown, on the desktop and in the phone
app (`TestTheCalmMarkIsAwakeAsItComesAndRestsAfterItsTail`). The parts that come in
one after another rise and do not fade. A fade draws each into a layer as large as the part for as long as it fades: the whole
entrance of the overview of twelve notices made 75 layers in a test, one for each part as it began to fade, and on the Home page that CI
reads, three parts as wide as the page (its header and the titles of two sections) were 1.1 MB of canvases and, after them, the 0.5 MB
scratch image that the toolkit keeps for good, 1.6 MB of what the heap had allocated 3 s after the page was shown. The entrance makes no layer now
(`TestThePartsOfTheOverviewComeInOneAfterAnotherOnTheirSpringsAndTheWindowRests` counts them, on the desktop and on the phone), as the picture of the installations, what is in use and the view
that a choice picks have never made one: choosing the map or the lists makes no layer, which the desktop and the phone could not afford
(`TestTheViewOfWhatIsInUse…` and `TestTheViewThatIsChosen…`). The web
interface, which draws transitions at no such cost, keeps the fade of its parts and fades the two views into each other.

A rise rests within a tenth of a dp of its place (`kit.RisePrecision`), which no eye tells from the place: where the toolkit's own precision,
a thousandth of a dp, lets a rise of 12 dp go on for 633 ms, it rests at 339 ms, and the 17 frames after that moved a part by less than a tenth
of a pixel each, drawn whole, and kept the window awake that long. It is for what moves by a distance (the parts, the rows, the views that are chosen,
the stamps that fly), not for a scale or an opacity, which a tenth would be most of.

### The Home page at the reading point

CI reads the Home page 3 seconds after "In use" shows (`settle` of `shared/tooling/internal/measure/measure.go`), and what the window
holds then depends on when it drew its last frame, because of two timers of the application (`ui/app.go`): the pages of its files are
taken out of the mappings of the process two seconds after its first frame (`settleDelay`, once:
[the pages that a start ran once](#the-pages-that-a-start-ran-once)), and the memory that the frames left in the heaps is given
back, and the pages again, two seconds after the last frame (`restDelay`). A frame that is drawn after the files were unmapped runs
the code of the drawing again and faults about 13 MB of code and library pages back, which stay mapped until the window rests. A
clock that keeps the window drawing past the unmapping costs those 13 MB in the reading, and nothing at rest.

The motion of the overview did that. Three clocks went on asking for frames after the entrance, with the tail of a touch that nothing
had made: the avatars, the calm mark and the water of the map. The window drew its last frame 3.2 to 3.3 s after "In use" (113 to 123
frames after it), 1.3 s after the unmapping, and the reading was 15.6 MB of PSS over that of HEAD (the median of 8 alternating runs;
18.4 MB in the session before). What this section said of that, that the Home page that CI reads is "about where its water comes to
rest" and that the window asks for its last frame 2.8 s after the page is shown on the desktop, was true of those clocks, and was the
regression.

Now the entrance has no tail ([awake on touch](design-system.md#awake-on-touch)): a region is awake as the page is shown for as long
as its motion takes, 0.6 s where it says nothing, 1.4 s at the most for what moves by its age, as the water of the map does, and rests
as the entrance ends, the last 250 ms of it a release on a quick spring. The tail is for what a person touches. As measured over
eleven runs of builds that log every frame (six on a quiet machine, five on a busy one), with 0 where "In use" shows:

| | Seconds |
| --- | --- |
| the first frame of the window | −0.21 to −0.06 |
| the last frame that the avatars, the calm mark and the water of the map ask for | 0.43 to 0.59, 0.54 to 0.69, 1.26 to 1.39 |
| the last frame of the window | 1.30 to 1.44 (23 to 30 frames after 0) |
| the files are unmapped | 1.79 to 1.94 (2.0 s after the first frame), 0.48 to 0.55 after the last frame |
| the window rests | 3.30 to 3.44 |
| the reading of CI | 3.0 |

The window draws nothing between its last frame and the unmapping, so that nothing is faulted back, and the timeline is that of HEAD,
which over six runs has its last frame at 1.32 to 1.43 s (28 to 33 frames after 0), unmaps the files at 1.84 to 1.95 s and rests at 3.32
to 3.43 s. The reading is therefore taken 0.3 to 0.4 s before the window rests, as HEAD's is: it holds what the frames of the entrance
left in the heaps, which the rest gives back. That is the cost of the entrance that the page has now, which is small since the parts rise and do not fade
([above](#motion-and-memory)): the map repainting a wider area, and the larger binary (the medians of the mappings over 5 runs, 3 s after the page is
shown: the heap of Go 11.3 MB against 10.8, the heap of C 8.2 against 7.8, the read-only pages of the binary 4.9 against 4.4, shared memory 0.46
against 0.29). 15 s after the page is shown, when the window has rested, the difference is that of the binary, which is 1.8 MB larger (39.2 MB
against 37.4): 0.4 MB of its read-only pages and 0.2 MB of the pool of shared buffers, which the first small repaint sizes.

On 2026-12-24 on this host under Xvfb (X11), alternating HEAD (2308393f) with the working tree one run at a time, in three sessions
of 10, 8 and 9 runs, the medians of the differences of paired runs of `vfxtool measure`'s Home page, at the points of 3, 7 and 15 s:

| | 3 s | 7 s | 15 s | Processor over the first 15 s |
| --- | --- | --- | --- | --- |
| the clocks as they were | +15.6 MB (+18.4 in another session) | +2.2 | +2.3 | +2.0 s |
| the clocks as they are, the three sessions (27 runs) | +3.2 (−0.2 to +7.7) | +1.0 (+0.4 to +2.3) | +1.0 (+0.1 to +2.5) | +0.2 s, all of it in the first 3 s |
| the same, the build of the third session alone (9 runs) | +2.7 (+0.3 to +4.8) | +1.4 | +1.2 | +0.2 s |
| the parts rising and not fading, the rises resting within a tenth of a dp (5 runs, the build as it is) | +1.5 | not measured | +0.6 | not measured |

The PSS of HEAD alone spans 45.5 to 50.0 MB over the 27 runs at 3 s, and that of the build 48.3 to 56.4. `vfxtool measure` as CI runs it
(9 runs, whole megabytes) read 47 MB for HEAD (45 to 50) and 49 for the build (47 to 51), +3 paired (−1 to +6), and 37 and 38 MB
for the versions of Node.js; of the build as it is (5 runs) 45 MB for HEAD (45 to 49) and 47 for the build (46 to 50), and 36 and 38 MB
for the versions of Node.js; `measure-lightweight` (5 runs, before the parts stopped fading, which a window that has no page does not draw)
21,272 KB of private memory for HEAD (21,196 to 21,492) and 21,472 for the build (21,180 to 21,668). What each change gave, as the median of the paired differences of one session of 7 to 9 runs (sessions
differ by about a megabyte):

| Change | 3 s | 7 s |
| --- | --- | --- |
| the entrance ends with a release of 250 ms on a quick spring and has no tail (1.4 s for every region) | +4.4 | +1.7 |
| a region that says nothing has an entrance of 0.9 s, 0.75 s, 0.6 s (taken: 0.6 s, that of the avatars and of the parts that come in) | +3.9, +3.2, +2.6 | +1.1, +1.9, +0.9 |
| taken: the parts do not fade as they come in (with 0.6 s) | +1.4 | +1.5 |
| not taken: the parts do not come in one after another | 0.6 to 0.9 less | none |
| a lower rate of frames while awake (24 a second) | none | none |

What the entrance costs to see is the water of the map, which comes to rest at 1.4 s (its last 250 ms are the quick release) where it
eased for 1.8 s more (the sparks on the channels, the light at the corners of the map), and the breath of the calm mark and of the
tiles, which ends with their entrance at 0.6 s and not at 1.4 s: a few pixels at the edge of the shapes (53 to 64 of the 1296 of the
mark, 54 to 180 of the 2304 of a tile, from 0.8 s on). The parts rise and no longer fade in on the desktop and the phone. A clock that asks for frames later than
about 1.9 s after the first frame of the window shows in this reading, whatever it moves, and a new motion names the entrance that it
takes and no more (`kit.AwakeSpec.Entrance`, 1.4 s at the most). Tests keep it (`TestEveryPictureMovesAsItAppearsAndThenRests`,
`TestTheTilesOfTheProjectsAskForFramesForTheEntranceAndTheTailOnly`, `TestTheCalmMarkIsAwakeAsItComesAndRestsAfterItsTail`), and the
web interface has the same numbers (`awake.ts`, which `awake_web_test.go` holds to them).

The versions to download, the page that CI reads second (3 s after its rows show), lay on the same edge. With the rows rising to within a
thousandth of a dp of their places, the window drew its last frame 0.88 s after the rows show (HEAD's: 0.43 s) and rested 2 s later, at
2.9 s: a reading a little early found it before its rest (78 MB in the curves of that build) and one a little late after it (39 MB). The
rises rest within a tenth of a dp now ([above](#motion-and-memory)), the last frame is 0.58 to 0.61 s after the rows show and the window
rests at 2.6 s, so that every reading is after the rest: 38.5 MB against HEAD's 37.7 in the mappings (4 runs), +0.8 MB, which is the larger
binary (0.5 MB of read-only pages, 0.1 of code) and 0.2 MB of the heap of Go.

### The surfaces and the memory

The generic components of the kit move on touch as well ([the surfaces](design-system.md#surfaces)), and what they add to what the window
holds is small, kept by tests, and measured:

- **Nothing that a dialog or a menu holds is scaled as it grows.** The toolkit rasterizes text that a scale draws larger or smaller at the
  size that it shows, in steps of an eighth of an octave, and keeps a font for each, as the label above did (25 sizes in one move left about 8 MB of
  C memory and 4 MB of Go heap). A dialog and a menu scaled in from 0.8 of their size before, which is 3 sizes of each text; a container
  transform from the button that opened the dialog would start at 0.3 and pass through 15, and a menu from 0.6 through 6. So the desktop and the phone
  move the panel and open a window on it, a clip of its box with the corners of the panel that follows how much of it shows, and the words keep their size in
  every frame: the 3 sizes of the version before are gone as well (`TestADialogAndAMenuScaleNothingAsTheyGrow`, which fails when a pose
  scales the panel). The web interface scales a layer that the browser rasterized once, which costs nothing of the kind. The memory of C that
  the sizes would have taken was not measured on the computer of this work; what is held is that none is added.
- **The breath of a button or a chip is made when the pointer first moves over it**, not when the control is built: made then it was 4.3 KB a
  control, and it is 0.6 KB (`TestAControlThatNothingTouchedKeepsNoBreath` holds a button or a chip that nothing touched to 35 000 bytes).
- **No layer is drawn and no image is kept.** The window of a dialog is a clip that the painter pushes as a shape and fills no mask with; the window
  that closes as the dialog goes is a track of the engine on the element that goes, freed with it; the light under the pointer is a gradient and
  the ripple a circle.
- **The heap of a control** over 700 of each (`runtime.MemStats`): a mix of buttons, chips, switches, avatars, fields and list items took 25 191 bytes a
  control and takes 27 025, which is 7 % more, the largest rises being a chip that is on (+4.6 KB, the room that its check mark takes has a motion of its own), a switch
  (+3.4 KB), a text field (+2.1 KB) and an avatar (+1.8 KB); the numbers of each are in [the design system](design-system.md#surfaces).
- **The frames and the allocations**: after the tail of a touch no frame is asked for, and a control that is awake allocates, per frame, no more than
  the toolkit does for the gradient of the light under the pointer (2), and nothing at rest.

### The tasks and the memory

The mark, the stages and the wave of a task, the row that comes to the list and the dock ([the tasks and the dock](design-system.md#the-tasks-and-the-dock)) move on touch as
well. The memory that they add to a process of the application was not measured; what is held, by tests, is that they keep nothing:

- **No image is kept and no layer is made at rest.** The parts draw paths and fills (the wave is three paths, the line, its shadow and its light, which keep their room between frames; the stages and
  the mark are the shapes of the shape library, and the light is gradients), so there is no mask or image to free, and the glyph atlas of a phone does not grow with them.
- **A frame allocates nothing in the code of the parts.** The paths, the stops of the gradients and the numbers that a frame needs are made once; what a frame
  allocates is what the toolkit allocates to paint a path or a gradient it is told to (`TestThePartsOfATaskAllocateNothingOfTheirOwnInAFrame`).
- **The one layer is the fade of a row that comes.** A row that is queued after the list was shown fades in, which draws it into a layer as large as the row for as long
  as it fades (some 14 frames); a test keeps that to 24 layers in the first 30 frames and none after, in the desktop and in the phone app. The dock makes none as it comes and goes,
  and a task that runs or ends makes none: the row only moves.
- **A task that runs holds its parts awake, and nothing else does.** While an installation runs the window draws the 30 frames a second of an awake region, which the
  pool of buffers and the heap that [ambient motion](#ambient-motion-and-the-memory) describes take as they take the frames of the pictures; once the task ended and the tail has
  passed (2 s on the desktop, 3 s in the phone app), the window is idle. After an end the row keeps what shows how far the task came for 1.4 s, and the dock stays on a
  task that succeeded for as long: each is one timer, which ends itself, and none runs at rest.
- **The frames and the cost**: a frame of eight running tasks costs 1.1 to 1.2 times what the loading indicators and wavy bars that the parts replace cost, at the median
  (3.7 to 3.9 ms against 3.1 to 3.5 on the software renderer; the budgets are 8 ms and 16 ms at the 95th percentile).
- **In the web interface a part is a canvas, and a canvas is pixels, so a part holds them only where it is seen.** A part that the window says is out of it (an `IntersectionObserver`) gives its pixels back (it sets the
  bitmap to size 0 and keeps the size that it has on the page, so nothing moves) and asks for no frame; where it is back, one frame fits it again and draws what it was. The canvas of a mark is its box and 6 px for its shadow at
  rest, and has the 21 px that the rings go out into only for the 0.9 s after its task ended well; a frame that needs more room than the canvas has is drawn again in the same call, so none is shown cut off. A hundred ended tasks at 1280×800
  and a pixel ratio of 2 held 8.8 MB of canvas before this, and hold 0.34 MB at rest (11 canvases) and 0.40 MB at most (13) while the list is scrolled; Firefox and WebKit give the same at that ratio. The groups "the pixels of a part" and
  "the room of a mark" of `task-parts.test.ts` keep it so. After the tail of 8 s no part asks for a frame, and none has a timer.

### The projects and the memory

The tiles and the rows of the projects ([the projects](design-system.md#the-projects)) move on touch, on the desktop and in the phone app, and what they add to what the window holds is small, kept by
tests and measured:

- **No image is kept and no layer is made.** A tile is a rounded square with its letters, drawn with a pose and a soft shadow. The rows come in with a pose and no fade, which would draw each into some 14
  layers (measured); a row that drops in is hidden by an opacity of 0 for the frame that lays it out, which paints nothing, and shown by 1, which makes no layer; the room that a row takes, and that of the fold of
  the ready projects, is a track of the engine (`TestTheFoldOfTheReadyProjectsOpensAndClosesOnASpringAndMakesNoLayer`, `TestTheRowsOfAListComeInOneAfterAnotherOnTheirSpringsAndMakeNoLayer`).
- **A frame allocates nothing at rest, and two with a tile awake**, which is what the toolkit takes to draw the light under the pointer (a gradient), the same as a row that the pointer is over made before the tiles were alive
  (`TestAnAwakeTileOfAProjectAllocatesNothingPerFrameOfItsOwn`, `TestAnAwakeTileOnTheProjectsTabAllocatesNothingPerFrameOfItsOwn`). The first 0.3 to 0.6 s after a first touch allocate some 120 times a frame,
  since the toolkit rasterizes the letters of a tile once for each size that its breath makes it, and keeps them; the test measures after that.
- **The heap** is what it was before the tiles woke, within the megabyte that the tests allow, once the entrance (and the tail of a touch, where there was one) is over. It grew by some 600 KB on the desktop the first time that the tiles woke,
  of which about 450 KB is the table of styles that the toolkit reserves once for the first pose that is animated, and by about 350 KB in the phone app; each wake after that adds some 14 KB, and the window
  draws no frame in a minute at rest (`TestTheTilesOfTheProjectsLeaveNothingAtRest`, `TestTheTilesOnTheProjectsTabLeaveNothingAtRest`).
- **The frames and the cost**: after the page is shown the window asks for frames for the entrance of 0.6 s, which has no tail after it, and for none after (it asked for about 2.4 s on the desktop and 3.4 s in the phone app). A frame with the
  tiles awake costs 1.4 to 1.7 times what it cost before at the median on the desktop (4.6 to 5.5 ms against 3.2 to 3.5, on the software renderer), and 2.2 to 3.9 times in the phone app, whose reason, the software renderer's
  cost of a pose and a shadow, is written in [the design system](design-system.md#the-projects).

### The frame of the web interface and the memory

The rail, the command palette, the switcher of environments and the connections move on touch as well ([the motion of the
frame](design-system.md#the-motion-of-the-frame)). That is the memory of a browser and not mygo's, so it is measured in Chrome (headless, 1280 by 800), with
the garbage collected twice (`HeapProfiler.collectGarbage`) 12 s after the page was shown, and again after a round of use (every destination, the
rail opened and closed four times, the palette opened, typed in and closed three times) and 12 s of rest. The page as it was, and the same page with
the motion of the frame and no other motion of the pages:

| What the page keeps | Before | With the motion of the frame |
| --- | --- | --- |
| The heap of its script at rest | 2,044 KB | 2,152 KB |
| The heap after the round of use | 2,601 KB | 2,839 KB |
| Nodes at rest, and after the round | 1,478 and 3,803 | 1,479 and 3,808 |
| Listeners of script at rest, and after the round | 60 and 118 | 79 and 137 |
| Animations, copies that leave, washes and bands of light left | 0 | 0 |
| The built page (one file, not compressed) | 723,936 bytes | 748,489 bytes (+3.4 %) |

- **What stays is the pill and the listeners.** The one node that is added at rest is the pill of the navigation, which the page keeps for as long as the
  navigation is shown. A copy of the palette that leaves, the wash of a device and the band of light over a code are made for their motion and taken away when its
  animation ends; a page that had been used for the round had none, and no animation. The 19 listeners are those that the clock of the rail, the stretch of
  a scroll and the arrivals of the connections add once, as the page starts, and they are the same after each round: no motion adds one.
- **No image is kept and no canvas is made.** A motion is a Web Animation of the keyframes of a spring, one for every frame of 60 Hz, which the page lets go when
  it ends, and the rail keeps four numbers (a place and a speed on each axis) for each icon that leans toward the pointer while it is awake, and none after
  its tail.
- **The heap grows from one round of use to the next by less each time** (+490, +130, +66 and +38 KB over four rounds; the page before the motion +376, +111, +43 and
  +23 KB), and the nodes and the listeners do not change after the first round (3,015 and 113 against 3,010 and 94): what grows is code that was compiled
  and what the pages cache, as it does without the motion, and not a motion that is kept.

### The settings and the memory

The settings move on touch as well ([the motion of the settings](design-system.md#settings-in-motion)), and, like the tasks, add nothing that stays.
The memory that they add to a process was not measured; what is held, by tests, is that they keep nothing:

- **The groups rise and do not fade, so they make no layer.** A fade of a section of the page would draw it into a layer as large as the section for as long as it
  fades; a rise is a pose, which makes none (where the processor draws the window, an offset from the section's place, `kit.MoveBy`, which makes none either). A test counts the layers of the tab or the page coming in, with the groups on their way, and finds none of their own
  (`TestTheGroupsOfTheSettingsRiseInOneAfterAnother` on the desktop, `TestTheSectionsOfTheSettingsRiseInOneAfterAnother` on the phone).
- **The layers that there are are the fades of what is small.** The eight swatches fade as they pop in, one layer each for as long as it fades, and none after (a test keeps
  it to eight); the lines of the notes of a release and of the preview of a backup fade as they come in, one layer each for as long, with the layers that the dialog makes as it
  opens, and none once the springs have settled.
- **No image is kept, and no size of glyph is added.** What is scaled is an icon (a path) for the pulse and a swatch (a fill) for the pop, so the glyph atlas takes no new size of
  text, on the desktop or on a phone; the ring of the colour that is chosen is a border that is drawn beyond the box of the swatch, and the colours of the two themes are worked
  out once. The web interface keeps no canvas for the fade of the colours: it registers the 48 colours of the roles (`CSS.registerProperty`), which the browser keeps for as long
  as the page lives (made once, at the first change of the theme, and not measured), and sets a `transition` on the root for 417 ms.
- **A frame allocates nothing of its own.** At rest it allocates nothing, on the desktop and on the phone; a frame in which an icon pulses allocates 4 times on the desktop, which is
  what the toolkit takes to draw an icon that is scaled, and none on the phone (`TestThePulseOfARowAllocatesNothingPerFrameOfItsOwn`,
  `TestThePulseOfAnIconOfTheSettingsAllocatesNothingPerFrameOfItsOwn`).
- **Nothing runs at rest.** A pulse sets one timer, for its 120 ms hold, which goes with the row and ends itself; after the springs have settled the window draws no frame, and a
  window that is hidden or has lost the focus draws none while they move. The web interface runs no timer but the one that ends the fade, 417 ms after it began.

### The plugins and the memory

The pages of the plugins and the dialog of the plan move on touch ([the plugins in motion](design-system.md#the-plugins-in-motion)), and, like the settings, add
nothing that stays. The memory that they add to a process was not measured; what is held, by tests, is that they keep nothing and draw next to nothing in layers:

- **The rows rise and slide and do not fade, so they make no layer.** A fade of a row as wide as the page would draw it into a layer as large as the row for as long as it
  fades; a rise and a slide are poses, which make none. The tests count the layers of the list of the plugins, of the versions and the options of a plugin, of the versions to
  download and of the cards of the registry while their rows are on their way, and find none (`TestThePluginsOfTheListSettleInOneAfterAnother`,
  `TestTheVersionsOfAPluginComeInFromTheEnd`, `TestTheRowsOfATabComeInFromTheSideThatTheTabIsOn`, `TestTheVersionsToDownloadRiseAsTheyAreListed` and
  `TestTheCardsOfTheRegistryRiseARowAfterAnother` on the desktop; the phone's are `TestThePluginsOfThePhoneSettleInOneAfterAnother` and its neighbours, which count the pages
  that the router pushes (the versions, the versions to download, the registry) from the frame after its slide, since the page that the router slides in is a layer of its own
  for those ten frames).
- **The fill of a button is a clip.** It is shown by a clip that the paint reads in each frame, over a pill that is made as the fill plays and gone when it has crossed: no layer
  and no image (`TestTheButtonThatUsesAVersionIsFilledAcrossAsItIsPressed`, `TestTheButtonThatUsesAVersionIsFilledAcrossOnThePhone`).
- **The layers that there are are small, and are over when the motion is.** The *Global* tag and the check are stamped on with a fade, a layer each for as long as it fades, eight
  at the most (`TestTheMarkOfTheVersionInUseIsStampedOnWhereAnotherVersionBecomesIt`); the buttons of the plan fade in layers of their own, and none is made once they have faded
  (`TestThePreviewOfThePlanComesInFromTheEndOnASpring` and `TestTheFieldOfThePlanComesBackFromTheStartOnASpring`, on the desktop and on the phone). The tester counts layers,
  not their pixels: the largest of them is a button of the plan, about 120 × 40 dp, which is 19 KB at one pixel to a dp and 77 KB at two, and the budget is 1 MB.
- **No image is kept, and no size of glyph is added.** What moves is a pose or a clip, and text is drawn at the size that it has. The cards of the registry, which are as wide as the
  page, are in their places at once where the processor draws the desktop's window (`kit.Env.Software`): moving them costs the software renderer more than a frame has
  (`TestTheCardsOfTheRegistryAreInTheirPlacesAtOnceWhereTheProcessorDrawsTheWindow`).
- **A frame allocates nothing of its own.** At rest it allocates nothing, on the desktop and on the phone. In the frames in which the rows move, no line of the code of the motion
  allocates: the test asks the profile of the runtime where each object of those frames was allocated (`testsupport.Allocations`), and none is in `toolchain_motion.go` or in
  `dialog_steps.go`, on the pages and on the dialog of the plan, on the desktop and on the phone; the clip of the fill allocates nothing at any place of its spring. A frame
  allocates what the toolkit allocates to paint: 11 to 131 objects on the desktop, the same with the rows and without them, and up to 12 more on the phone, where the page that the
  router slides in is painted again as its rows move (an avatar hashes its name and fills its shape each time it is painted).
- **Nothing runs at rest.** The loops of frames of a row, of a mark and of a fill end with their springs, and the window asks for no frame afterwards. On the web each is a Web Animation
  whose keyframes are the spring, that ends where it goes and leaves no style behind; the one thing that stays is the watch of the sheet of the plan, a `MutationObserver` and a
  `ResizeObserver` that are made as the sheet opens, run only as it changes and are let go as it closes.

### The system, the navigation and the palette and the memory

The blocks of the page of the SDKs of the system and the rows of the page of the notices rise by their pose, as the rows of the plugins do, and make no layer
(`TestThePartsOfThePageOfTheSystemSettleInOneAfterAnother` and its notices, phone and reduced-motion counterparts count them). The blocks of the system page are as
large as the cards of the registry, so the desktop has them in their places at once where the processor draws the window, as it has the cards (`Arrival{Heavy: true}`): what
a pose asks the software renderer to paint again is the whole of a block. The state of each is lazy: a part that is not among the first 8, or that comes after
the page was shown, has no spring and no timer. The badge of a destination keeps its pop and its counter only while it is there or on its way out; the icon bounce
is one spring per destination, made when the bar is. The rows of the palette are kept by a key (`paletteSlot`: the command, the heading and the avatar) and no longer made anew by each update,
which was work spent again (every row, its avatar and its text layout were built anew as a letter was typed) and not memory. The pull to refresh is one small state per tab
(`pull`: two signals, two closures and one watch), the whole-row pulse one spring and one watch per row that holds a setting, and a counted line two labels and a counter: none runs at rest, and the
window asks for no frame once the last of them ends.

## Where the memory goes

mygo 1.0.0-beta.8 took more on the Home page than mygo 0.11.1 did, and where the difference lies was measured on 2026-12-09, in
the sandbox, with the build before the two changes that follow: the medians of seven runs of it, and of five runs of a build
of mygo 0.11.1 (run in the devcontainer image of the repository, which has GTK 3, and reading about 2 MB above the table of
[the results](#results)), read 3 s after the Home page appears from the mappings of the process (`/proc/PID/smaps`):

| MB of PSS on the Home page | mygo 1.0 | mygo 0.11.1 |
| --- | ---: | ---: |
| The executable: code, read-only data and the tables of types (pages of the file) | 26.4 | 20.9 |
| The executable: relocated data (private copies, written by the dynamic linker) | 3.2 | 2.2 |
| The libraries (pages of files): 114 with GTK 4, 67 with GTK 3 | 23.6 | 17.9 |
| The libraries: relocated data | 2.2 | 1.1 |
| Fonts, the caches of fontconfig, locale and icons | 2.4 | 1.9 |
| The heap of Go and the metadata of its runtime | 11.7 | 12.8 |
| The heap of C (the main arena of glibc) | 18.9 (11 to 23) | 3.3 |
| The pixel buffer of mygo, the arenas of threads, stacks and the rest | 7.5 | 5.7 |
| Shared memory of X11 (GTK 3 draws through a shared image) | 0.3 | 2.0 |
| **Total** | **96.2** (88.8 to 100.0) | **67.5** (67.1 to 68.3) |

Of the 28.7 MB between them, 15.6 MB (54 %) are the heap of C that the frames of the window leave, 6.5 MB (23 %) the
larger executable (7.5 MB larger as a file, and the relocations of a program of that size), and 6.8 MB (24 %) GTK 4 and
its libraries against GTK 3 and its fewer; the buffers, the heap of Go and the shared memory net out.

- **The heap of C.** Each frame of 1280 × 820 makes blocks of 4 MB in C: the copy that mygo makes of it for the texture of
  GTK (`g_bytes_new`, which lives until the next frame replaces the texture), a surface that the Cairo renderer of GTK makes
  of that texture, and in some frames one more for the frame; the pixel buffer of mygo is a block of 4 MB that stays as long
  as the window does. glibc maps the first blocks by themselves, raises its threshold to the size of the first that is freed,
  and takes every later block from its heap, whose room stays resident until `malloc_trim`. At the reading the heap held 11 to
  23 MB, about 15 MB of them blocks of frames; at rest it holds 7.7, 4.0 of which are the copy of the frame that is shown
  (mygo 0.11.1 at the Home page: 3.3).
- **The pages of files.** The executable and the libraries are resident far beyond what runs: after `clear_refs`, the pages
  that the application touched in the three seconds after the Home page appeared were about 12 MB of the 54 MB of pages of
  files that were resident (PSS 52.4). The rest is what the start ran once (the initialization of 137 packages, the
  registration of the types of GTK, the relocation of 114 libraries), and the 64 KB that the system maps around each page
  that runs, which `MADV_RANDOM` does not stop. The libraries of GTK 4 bring GStreamer, Vulkan and CUPS with them (and with
  CUPS, GnuTLS and Kerberos), which load whether the application uses them or not.
- **The heap of Go** is not where the memory is: 4.1 MB live at the Home page (an exact profile), of which the packages of
  the application hold 0.25 MB; the engine of mygo holds 1.4 MB, 0.8 of them the table of its styles, which grows with
  the elements of the page, and its scene 0.6 MB. The catalogues of the languages parse to 0.1 MB, and the icons are
  parsed when they are drawn.
- **With the window closed** the private memory is 19.5 MB against 13.5 (three runs each): six causes of about 1 MB each
  (the heap of Go and that of C, the relocated data of the executable and of the libraries, the metadata of the runtime, the
  arenas and the stacks of more threads), each the size of the larger executable or of GTK 4's dependencies. None has a
  lever in the application.

### What was changed

Two changes follow from it, and are in the code: the heap of C is trimmed while the window draws, which the frames
fill (see [Motion and memory](#motion-and-memory)), and the pages of files that the start ran once are taken out of the
mappings of the process ([below](#the-pages-that-a-start-ran-once)). Seven runs of each build in the sandbox,
interleaved in one session, the medians with the range, in MB of PSS:

| Build | Home | Versions |
| --- | ---: | ---: |
| Before | 96 (88 to 100) | 85 (80 to 85) |
| The heap of C trimmed while the window draws | 92 (84 to 92) | 84 (81 to 85) |
| The pages of files unmapped | 71 (61 to 73) | 44 (39 to 46) |
| Both | 63 (62 to 64) | 44 (44 to 46) |

With the interface in Chinese (five runs each) the two changes took the Home page from 104 to 75 MB and the Versions page
from 97 to 58: the two CJK fonts hold about 10 MB there, of which 5 stay, as fonts are not unmapped. The processor on
the Home page, over 15 s, took 11.7 % of one before and with both.

What was tried and did not pay for itself:

- **A threshold of 1 MiB for the mapping of blocks in glibc** (`MALLOC_MMAP_THRESHOLD_`, or `mallopt`), so that the blocks
  of the frames are mapped and given back each time: the Home page read 56 MB with the unmapping, where the trim reads 63,
  but the processor took 15.5 % instead of 11.7 % while the water of the map flows, 2.3 ms for each frame, which maps and
  faults three or four blocks of 4 MB. The trim costs about a millisecond in the second.
- **`GTK_A11Y=none`, `MALLOC_ARENA_MAX=1` and `GOGC=50`** each moved the Home page by 3 MB or less (accessibility stays
  on); `GOGC=50` doubles the collections and gains nothing once the heaps are given back.
- **A build without PIE:** the anonymous memory falls by 3 MB, but the executable at an aligned address is mapped in huge
  folios, and the Home page read 7 MB more (61 against 54 with the other changes), besides losing a hardening.
- **`MADV_PAGEOUT` in the place of the unmapping** with the window open changed nothing in the sandbox: the pages of the
  executable are dirty there (the file was just copied in) and the libraries are shared with the X server.

Not measured: the runners of CI, whose kernel and page cache differ (how much the unmapping saves depends on how many pages
of a file the kernel leaves resident after a start, which is a setting of the kernel); a session of a desktop, with its modules
of GIO (dconf, GVfs), an input method, a screen reader, a Wayland compositor and a GPU, none of which the sandbox maps; and
mygo 0.11.1 in the image of the sandbox itself.

What the toolkit could still give back, for egoist/mygo: `PresentDamage` copies each frame (4.0 MB) for the texture, where a
buffer wrapped with `g_bytes_new_with_free_func` would take one of the three or four blocks of a frame out of the heap;
`IdleSurface.Idle()`, which calls `malloc_trim`, has no caller in mygo 1.0.0-beta.12; the pixel buffer and the copy that the
texture holds stay for as long as the window does, 8 MB at rest; and the table of styles holds 0.8 MB at the Home page and
2.1 MB at the Versions page.

## The pages that a start ran once

A start runs a great part of what the process maps once: the initialization of every package, the registration of the types
of GTK, the relocation of its libraries. The system maps sixteen pages around each page that runs, so nearly the whole of
the executable and of GTK's libraries is resident after it (about 54 MB of PSS in the sandbox), where the frames of the
overview run about a fifth of that. Two seconds after the first frame of a window (`settleDelay`), and each time the window
rests (two seconds without a frame, before the heaps are given back), the application takes the pages of its executable and
of its libraries out of the page tables of the process (`unmapFiles` of `ui/memory_linux.go`: `madvise` with
`MADV_DONTNEED`, on the ranges that `/proc/self/smaps` lists, which takes about 10 ms). What runs again is mapped again from
the page cache of the system, by minor page faults that read no disk. Unlike
[the paging out of a closed window](#what-the-application-does-about-the-pages-of-files), it does not evict the pages from the
cache, which would make the next window read them from the disk.

What this is, and is not. The pages stay in the page cache until the system needs the room, so no memory of the computer is
freed at that moment. What falls is what the process maps, which PSS and RSS count, which the report of memory in pull
requests compares and which a task manager shows, and which the system may take back at once where it needs the room; the
application pays for it with the page faults of the pages that it runs again, which showed no change of the processor in the
measurement above. Of the two changes, the trim of the heap of C gives back memory that the application held, and the
unmapping lowers what it maps.

`MADV_DONTNEED` destroys the contents of anonymous memory and of the pages of a file that the process wrote, and the ranges
come from a reading of `smaps`, so the application gives it only where it cannot have done either:

- to the executable and to the files that are named as libraries (`.so`), which the process does not unload (nothing in
  mygo, and no `dlclose` in GTK's dependencies), and not to fonts, locale files and caches, which Pango and fontconfig map
  and unmap while the process runs;
- to the mappings that are code or read-only data (`r-xp`, `r--p`) with no page that the process wrote (the relocations of
  the dynamic linker are written pages), which `smaps` counts under `Anonymous` while it is in memory and under `Swap`
  while the system has it out (both 0), and with something resident;
- after reading each range again as `/proc/self/map_files/START-END`, just before the call: a link that exists only for a
  range that is exactly one mapping of a file, and that must still be the executable or a library. What is left is the
  microseconds between that link and the call, and it needs a library that is unloaded and another mapping placed at its
  address.

Where the kernel does not show those links (before Linux 4.3 they were for root), or the program is not on Linux, nothing
happens. A window that closes cancels the timer of the first unmapping, and the next window sets it again.

## The lightweight mode

With other devices allowed and the lightweight mode on, closing the window leaves the
application running without it (see [the architecture](architecture.md#the-window-and-the-lightweight-mode)).
`vfxtool measure-lightweight` measures it the same way as the table above — one process,
smaps_rollup, a fresh home directory with the fake vfox, settled after start. On the same WSL2
host, under Xvfb with the end-to-end build in English, on 2026-12-10 with mygo 1.0.0-beta.10, on
2026-12-09 with mygo 1.0.0-beta.8 for the build before, and on 2026-12-02 with mygo 0.11.1, the medians of three runs settled for ten seconds each, as CI settles
them (the row with the window open, which the tool does not print, was read by a copy of it before it
closed the window):

| State | RSS | PSS | RSS before | PSS before | RSS with 0.11.1 | PSS with 0.11.1 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Window open, overview, other devices allowed | 47 MB | 42 MB | 89 MB | 76 MB | 79 MB | 64 MB |
| Window closed (`lightweight-idle`) | 41 MB | 34 MB | 65 MB | 52 MB | 55 MB | 40 MB |
| Window closed, a browser paired and past its first inventory (`lightweight-loaded`) | 45 MB | 37 MB | 67 MB | 54 MB | 59 MB | 43 MB |

"Before" is the build before the trim of the heap of C while the window draws and the unmapping of the pages of files
(`42f39a7`, with mygo 1.0.0-beta.8). In the same session the build with the two changes, still on beta.8, read 46 and 41 MB
with the window open, 41 and 34 MB with it closed and 45 and 38 MB with a browser paired: beta.10 moves none of these by
more than 1 MB.

With its window closed, mygo 1.0 held 20.6 to 20.7 MB of private memory (21,044 to 21,184 KB) in the
three runs, about what it held with beta.8 (20,976 to 21,096 KB), and the build before the two changes
too (21,024 to 21,128 KB): the unmapping lowers what the process maps, which
RSS and PSS count, and the private memory is the heap and the written pages, as it was after the heap of C was given back
([motion and memory](#motion-and-memory)). mygo 0.11.1 held 15.8 MB ([below](#what-the-lightweight-mode-holds)); the 5 MB more are
spread over six causes of about 1 MB each ([where the memory goes](#where-the-memory-goes)). The PSS of a run on this host depends
on which other processes map the same libraries: three runs with mygo 1.0.0-beta.6 earlier on 2026-12-09 read 47 MB of PSS with the
window closed, where the three before the changes read 52, at the same RSS (64 to 65 MB) and the same private memory (20.5 to
20.6 MB), so it is the RSS and the private memory that compare here.

How far the window had got when it was closed once swung the resident memory: while the
lightweight measurement closed it at once, CI read the same build at 42 MB for the idle state on
eight of eleven runs and at 48 or 49 MB on the other three, and the tray measurement, which waits
five seconds for the window to load before it closes it, read 48 or 49 MB on all eleven. The
measurement now waits in the same way (see [Beyond the desktop](#beyond-the-desktop)). The private
memory (the heap and the stacks, which `measure` keeps as `Private`) is what the report judges.
Before the wait, between runs of one build on the devcontainer it moved by about 1 MB, where the
resident memory moved by 6 MB; with the wait, three runs of one build moved by 0.1 MB of private
memory.

Closing the window frees what the window held: its widgets, the shared-memory buffer
that it drew into, the page, the lists and the listeners (about 5 MB). It does not unload
the toolkit, and most of what stays resident is not memory that the application holds. On
2026-11-04, before the application told the system which pages of files it does not want (below),
a closed window left 57 MB resident on this host, of which 15.6 MB was private memory, the heap and
the stacks. The rest was clean pages of files, which the system can take back whenever it needs the
memory: the code of the executable that was touched (17 MB: a Go executable is mapped whole, and the
system maps sixteen pages around every one that runs), the fonts that the toolkit mapped (10 MB),
GTK 3 and the libraries it loads. A desktop application keeps them for as long as it runs, so the
lightweight mode saved a few MB, and its point is not memory: it is that the server for other devices,
its sessions and the tasks that run go on without a window, and that the window comes back from the
icon in the tray or by starting the application again.

### What the lightweight mode holds

The report judges the private memory: the heap of Go, the heap of C, and the pages of the
executable that were written. On 2026-12-02 on the same host, under Xvfb with the end-to-end
build in English, the medians of three runs: with its window closed, the application before
the rework of its interface (`29ebaf0`) held 14.4 MB, the rework 19.5 MB at first, and
15.8 MB after the changes below. Where the memory went was found with the mappings (`smaps`, where the
heap of C is `[heap]`), the classes of memory of the runtime of Go, a heap profile of every
allocation, and a trace of the live allocations of C.

| What held it | Now | Saved |
| --- | --- | ---: |
| Every plugin profile was read at the start and kept, with its compiled patterns, and so were the files as read, for the online directory; the message catalogue kept its `@` metadata; and patterns with large counts, such as `{0,127}`, compiled into as many copies of their classes | A profile is read when first asked for (`profile.NewLazyRegistry`); a look at every profile keeps none, and closing the window lets go of those read (`Workspace.ForgetProfiles`); the online directory keeps the SHA-256 of the files; a catalogue keeps its messages (`i18n.ParseMessages`); lengths are checked apart | about 1.7 MB |
| The words of the map were drawn under the scale of their nodes as it appeared, each size a font of C of its own ([motion and memory](#motion-and-memory)) | Only the shapes grow, and the words fade in | about 1.1 MB |
| The map wrote in weights and sizes of its own, each a font of its own | It writes in the weight of the labels of the type scale, and its initials as the avatars | about 0.7 MB |

Of the 1.4 MB that it holds more than that build, about 1 MB is the heap of Go: the room
that the spans which still hold something leave, metadata of the collector and stacks, for
its live objects are the same within 0.1 MB; about 0.25 MB are the written pages of the
larger executable, and 0.15 MB the heap of C. `GOGC=50` took about 0.4 MB more off,
for twice the collections; it is not set.

### What the application does about the pages of files

With the window open, the pages that the start ran once are taken out of the mappings of the process
([the pages that a start ran once](#the-pages-that-a-start-ran-once)); what follows is what happens once the window is closed.
When the window has stayed closed for two seconds, the application tells the system that it does not want
those pages for now (`App.scheduleTrim`, `pageOutFiles` of `ui/memory_linux.go`): `madvise` with
`MADV_PAGEOUT`, from Linux 5.4, on the mappings that are the code and the read-only data of files and have
no page that the process wrote. The system takes them back at once instead of when it needs the memory
of another program, and then the resident set is what the application runs. The pages that other programs
map too, as those of the libraries of the desktop, are left where they are by the system, which pages out
only what one process maps. A window that opens in the two seconds, which needs them, cancels it; and the
pages come back when something runs them: the first request that the server for other devices got after a minute of
idleness took 14 ms in one measurement and under 1 ms in the next, where it took 1 ms before, and a window
opened from the icon in the tray took 0.15 to 0.25 s, as it did (0.19 s). Sampled for three minutes the
resident set does not creep back.

On 2026-11-04 on this host it came to 11 MB of RSS and PSS less at rest and 8 MB less after a browser had used
the application: with the window closed, from 57 MB of RSS and 44 MB of PSS to 46 and 33 MB, and with a browser
paired, from 58 and 45 MB to 50 and 37 MB, as three runs of each build agreed to the megabyte. Private memory does
not change by it beyond what runs of the same build differ by: the reading of
`/proc/self/smaps` that finds the mappings leaves no garbage that the collection after it does not return
(it is read line by line and taken apart where it lies), and the measurements show 0.2 MB more of private
memory with it. Where the system does not have the call, or the program is not on Linux, nothing happens.

The scheduler of Go uses at most four processors (`limitProcessors` of `main.go`), unless the user sets
`GOMAXPROCS`: the work of the application is waiting, for vfox and for the window, and each processor
that the scheduler uses keeps caches of memory of its own. On a machine of 16 threads this is 0.5 MB less of
private memory, 15.2 against 15.7 MB; on a machine of four or fewer it changes nothing. Setting
`runtime.GOMAXPROCS` when the window closes did not help (0.2 MB worse): it helps only at the start, and
the call at the start of `main` gets most of what the variable does.

### What it does not change

- **The glyph atlas of the toolkit.** The text system of mygo keeps the masks of the glyphs that the window drew in
  an atlas that doubles when it is full, up to 4096 by 4096 bytes, 16 MB, and never shrinks again. A window
  that drew text at many scales (a spring that scales a dialog, or a first frame at an odd size) leaves it at its
  largest, and the application without its window holds those 16 MB. It is the toolkit's, a process-wide
  state that the application cannot reach. It happens in about one of five runs of the end-to-end scenarios,
  which read the window far more often than a person does, and it was never seen in the forty runs that did not
  use the automation plugin. That is why the cost of the icon in the tray is measured with
  `vfxtool measure-lightweight --tray`, which does not.
- **The reclaim of the system.** On this WSL2 host the resident set of an idle process falls by itself after two
  minutes, from 64 MB to 40 and then to 36, with the private memory where it was: the system takes back the
  clean pages that nothing runs. The numbers above are measured after ten seconds, before that, and on a
  machine that does not reclaim, the pages paged out are what the system takes back sooner.

The headless server that the application had before, a binary without the user interface that
was started from the command line, used about 11 MB. It is gone: the application is a
desktop application and has no command line. A process without the toolkit would be a second
program, or the same one started again without its window, and that would drop the paired
sessions and the tasks that run at the moment it takes over.

## The tray icon

The icon in the tray that stands for the application while its window is closed (see
[the architecture](architecture.md#the-tray)) is made when the window closes and removed when
it opens. The rows above are therefore the rows without it where nothing shows an icon, as on a CI
runner: with a window it holds nothing.

The icon is now drawn by the application itself, over the session bus, and loads no library for it, which the
table below does not show: the table is of the version that loaded `libayatana-appindicator3`, measured on this
host before it was replaced. The present icon, measured by `vfxtool measure-lightweight --tray` in the devcontainer
of the repository (WSL2, Ubuntu 26.04) in six runs, costs between −440 KB and +720 KB of resident memory, which is
within the noise of the machine (a mean of −73 KB), and between −48 KB and +208 KB of private memory (a mean of
122 KB): the connection to the bus, the items and the registration of the icon. The runs differ by more than the
icon costs, so the figures are ranges. Where no host shows the icon, it waits holding no connection (see
[the architecture](architecture.md#the-tray)), so the rows without a host are the rows without an icon. CI measures
the icon on its runner, with the same tool (below). With mygo 1.0 and GTK 4 the cost is the difference of two runs whose
heap of C the frames of the window had grown by a different amount before it closed, which swung it from −7.7 MB to
+11.6 MB, past the budget of CI; since the application gives that heap back
([motion and memory](#motion-and-memory)), the icon costs between −36 KB and +208 KB of private memory, in four runs
under Xvfb, and −172 KB on the runner of CI (`cbbf58f`, mygo 1.0.0-beta.8).

With the library, where there is one, the icon cost little. Measured on the same host before the pages of files were paged
out, with a stand-in StatusNotifier host that registers as `org.kde.StatusNotifierWatcher` (package
`trayhost` of the tooling), the same build, the window closed, as the mean of five runs. That session read about
6 MB above what the same build read outside it for the same state, so only the differences between its rows count:

| State | RSS | Private memory |
| --- | ---: | ---: |
| No icon, with the library that draws it loaded (mygo does when the system has it) | 64.1 MB | 15.6 MB |
| The icon in the tray | 64.5 MB | 15.7 MB |
| Without the library, which also means no icon | 63.8 MB | 15.5 MB |
| An icon made where no host shows it, as `libayatana-appindicator3` falls back to `GtkStatusIcon` | 71.2 MB | 17.4 MB |

- **The icon shown** adds 0.4 MB of RSS and 80 KB of private memory. The 0.4 MB are clean pages of
  the libraries that draw it, and about what two runs of the same build differ by.
- **The library** (until this change) is loaded by mygo when it starts, whenever the system has it and whether an
  icon is made or not, which costs about 0.3 MB of RSS and 70 KB of private memory in every
  state. The Debian package recommends it, so a default installation has it.
- **The fallback** (until this change) is where memory would go: 7 MB of RSS, 1.8 MB of it private, for the image
  loaders of the desktop that GTK starts to decode the picture of an icon that no panel shows
  (on Ubuntu 26.04 `glycin` alone is 3 MB). That is why the application makes its item itself, with no library in between, and why the item waits for
  a host instead of falling back to that icon.

With the pages of files paged out and the processors limited, the icon is far inside what the application
saved. With the icon in the tray, in the session of the stand-in host, the application then held 15.2 MB of private
memory on this host where it had held 15.6 MB without the icon before, and its resident set was 11 MB smaller.

CI keeps the cost where it is. `vfxtool measure-lightweight --tray` (the last step of the `measure-remote` job)
runs the application twice in the same way, where nothing shows an icon and against the stand-in host, and fails the job
when the icon costs more than 5 MB of resident or 1.5 MB of private memory: room for the noise of a runner, and
less than the fallback costs, so that an icon made the way the fallback makes it is caught. It does not use the
automation plugin, for the glyph atlas above. Where there is no host, the scenario of the icon (`vfxtool e2e-run tray`, in its part `tray-late`) checks that the application runs
on, and that the icon takes its place when a host comes up. Of the other ways to win the 0.4 MB back that were measured, none is in the code except the
two above: `malloc_trim` after the window closes changed nothing with GTK 3 (with GTK 4 it gives back the room of the
textures of the frames, and is in the code), `MALLOC_ARENA_MAX=1` saved 0.1 MB, and a
second `debug.FreeOSMemory` a few seconds after the first saved 0.2 MB of private memory and nothing of
RSS (the collection that follows the paging out is that call). What stays in the Go heap after the window closes
is, among other things, the text engine of mygo (its paragraph cache, its glyph atlas and its SVG paths), which
the application has no way to release.

With the library, the runner of CI, Ubuntu 26.04 on GitHub, agreed with these numbers, as two runs of the job on
the same code showed: the lightweight mode settled at 45 MB of RSS and 31 to 32 MB of PSS, and at 47 to 48 MB and 34 to 35 MB
with a browser paired, where this host read 46 and 33, and 50 and 37, on 2026-11-04; and the icon in the tray cost 0.5 MB of
RSS and 0.06 to 0.18 MB of private memory there, where it cost 0.4 MB and 0.08 MB here.

## Beyond the desktop

The pull-request comment also tracks what the desktop table does not: the
lightweight mode and the phone app. Each has its own
method, units and noise; compare the rows of one comment, as with the table
above.

- **Lightweight mode.** `vfxtool measure-lightweight` starts the end-to-end build of the
  application under a display (`xvfb-run`) with a fresh home directory, the fake vfox, and
  settings with other devices allowed and the lightweight mode on. The end-to-end build writes a
  pairing link to the file that `VFOX_PLUS_E2E_LINK` names and closes its window on `SIGUSR1`,
  which a release build has no code for. The tool closes the window five seconds after the
  pairing link is written, once the window has loaded what it loads when it starts, and prints
  the RSS, PSS and private memory of the process tree at two settled points: `lightweight-idle`
  with the window closed and no browser, and `lightweight-loaded` with a paired browser past its
  first inventory over server-sent events. With `VFOX_PLUS_MEASURE_SMAPS` naming a directory, it
  also keeps there the mappings of the application at each point, read after its reading
  (`idle.smaps` and `loaded.smaps`; CI uploads them as `memory-lightweight-smaps` for seven
  days): they tell the heap of C (`[heap]`) from that of Go and from the pages of files, and are
  no part of the report. Only the private
  memory is judged (see
  [Memory in pull requests](#memory-in-pull-requests)). With `--tray` it measures instead what the
  icon in the tray costs (see [The tray icon](#the-tray-icon)). A Ctrl-C or a SIGTERM that
  interrupts it ends the application and removes the home directory.
- **Phone app.** The `emulator` job of `phone.yml` installs the APK on an emulator
  (API 37.0, x86_64), cold-starts it five times, settles after each start, and reads
  `dumpsys meminfo`: `memory (apk-cold)` is the median of the five, in MB (see
  [The phone app](#the-phone-app)). Emulator boots vary more than GitHub runners, so a change
  counts only past 5 MB and 10%.

In CI the `measure-remote` job of `mygo.yml` uploads `memory-lightweight`,
`memory-lightweight-private` and `memory-lightweight-smaps`; the `emulator` job of `phone.yml` uploads `memory-android`,
and `memory.yml` reports when either workflow ends, waiting for a still
running phone run like for the rest. The sections render below the desktop
table with the numbers of the pull request next to `main`.

Coverage gaps: the emulator is not a phone, and it draws with a software GPU
(`lavapipe`), so the numbers of the phone app are not those of a device.
`vfxtool webheap` can still read the JavaScript heap of the paired `/app`
page of the gateway locally (next to a screenshot), for diagnosis only, not for the CI
report: it never measures the browser process around the page, so the heap
numbers do not stand for the browser or the phone app.

### The phone app

`vfxtool measure-apk` measures the phone app on an emulator (API 37.0, AOSP's image, x86_64,
with a software GPU), with `dumpsys meminfo` after 20 seconds of settling. When a report holds no
memory (`dumpsys meminfo` can answer `DUMP TIMEOUT` right after the boot of an emulator), the
reading is asked for again, up to four times and five seconds apart; the start is not repeated.
One run gives two numbers, in MB:

- `memory (apk-cold)`: the first screen, after a cold start through the launcher. With
  `--cold-runs N` the app is started cold N times, each start settles for the 20 seconds, and the
  line is the median of the N readings (the PSS and the RSS each have a median of their own); CI
  asks for five. It is the line of the report, in the artifact `memory-android`. Beside it the
  run writes the readings in the order of the starts (`memory-cold-samples.txt`) and the whole
  report of `dumpsys meminfo` of every start (`meminfo-cold-N.txt`), and that of the paired reading
  (`meminfo-paired.txt`), which show which category of memory moved when two runs differ. CI keeps
  them in the artifact `phone-e2e-android`, in `memory-android/`.
- `memory (apk-paired)`: the same process once it is paired, with the four tabs visited. CI
  keeps that line in the artifact `phone-e2e-android`, with the screenshots and the log of the
  app. The report reads one line, from `memory-android`, so this one is not in it.

The paired session starts with the deep link `vfoxplus://pair?link=…`, which opens the pairing
screen with the one-time link filled in. `measure-apk` then taps the confirmation (when the
dialog says that the computer did not answer, before the confirmation or after it, it closes the dialog and
opens the link again, or confirms where the dialog of the trust took its place meanwhile, and it opens the link
again where no dialog comes; it tries three times in all, and it taps the confirmation again where two dumps in a row, 10 s or more
after the tap, still show the dialog asking, as where a dialog of the system took the tap), waits for the app to log the pairing, takes a screenshot and a dump of each tab, and
fails when the log of the app has an error. With `--check-back-key` it first presses the key back with
the dialog of the trust open: the dialog must close and the app must stay in front, which no test of
the screens can see (mygo 0.10.0 took a back that nothing of the window claims as the end of the app,
and a dialog did not claim it, [egoist/mygo#2088](https://github.com/egoist/mygo/issues/2088); since 0.11.0
a back that a dialog takes is reported taken, and this check keeps it so). With
`--check-input-type` it then focuses the field of the pairing link and reads, from the input method
service, what the app asked the keyboard for: the keyboard of addresses, with no capitalization and
suggestions off, which the fields of the web interface have (a plain field of mygo gets the capitalization
of sentences and the corrections of the keyboard on Android). With `--check-dialog-insets` it opens,
after the paired session is measured, the chooser of the distributions of Java, a dialog as high as
the window allows, and fails when it goes under the status bar or the navigation bar of the device
(from `dumpsys window`), which the app draws under. With `--check-map-tap` it taps, after those, a
project on the map of what is in use, and fails unless its page opens: a finger of a phone leaves the
screen as it lifts, which only a device shows. With `--check-back-after-recreation` it then opens the
plugin registry and has Android make the activity again, with the bold text of the accessibility, as a new
colour of the wallpaper would: the registry must still show, not the dialog of the pairing link opened once more,
and the key back must then lead to the toolchain with the app in front, which mygo itself keeps, and this check
keeps it so. With `--check-restore` it ends by starting the paired app again,
which must be paired still, having the system back it up (with the local transport of `bmgr`), clearing its
data, which takes its keys of the keystore, and restoring the backup, as on a new phone: the app must then ask
to pair again, as a backup of it must hold nothing that signs in (`mygo/phone/store`). It then wipes that
backup and leaves backups as they were, as Android restores what it keeps into the next install of the app,
such as that of the pictures. It needs no debuggable build and no `run-as`: the link
reaches the app the way a link opened on the phone does. The desktop application that CI measures
against runs against the fake vfox as a machine that has Node.js, Java and Flutter installed (`VFOX_PLUS_FAKE_INVENTORY=profiles`, with
two projects), so the tabs that the paired line is measured on hold SDKs and plugins, as a person's do. It is
the same computer whatever the pictures of the guide show: those are taken apart, in a run started by hand,
against a machine with every official plugin ([Screenshots](contributing.md#screenshots)). To run it yourself, start the
end-to-end build of the desktop application with `VFOX_PLUS_E2E_ADDRESSES=10.0.2.2` and a file for its loopback
link in `VFOX_PLUS_E2E_LINK` (see [the packaging page](packaging-android.md#continuous-integration)), and run
within five minutes:

```sh
vfxtool measure-apk --apk APK --output DIR --screenshot DIR/first.png \
  --loopback-link-file LOOPBACK --link-host 10.0.2.2 --pair-link-file LINK --shots DIR/shots --mobile-network
```

The tool pairs with the computer over its loopback server at once, and writes to `LINK` each pairing link that
it asks the computer for. Without `--loopback-link-file`, `--pair-link-file` names a file that holds a pairing
link that was made before, such as one of `vfxtool phone-link`, which works once and for five minutes. With
`--mobile-network` the device keeps to its mobile network for the paired session, where it reaches the computer
without its WiFi, which drops every few seconds on some emulators; the cold starts are on the network that it
starts with. A device that adb reaches over the network, as a phone with wireless debugging, keeps its WiFi, which
adb's connection goes through.

Three more checks need what the memory run does not give the emulator, and CI runs them in two sessions, each on an
emulator of its own (`shared/scripts/phone-flows.sh`, see
[the packaging page](packaging-android.md#continuous-integration)): `--check-live-scan CAMERA_FILE` in the camera
session, and `--check-plan` and `--check-palette` in the plan session, which pairs the phone with the deep link. They come last, after the memory of the paired
session is read and every check above is done, so they change none of the numbers. `--check-live-scan` pairs the
phone through its camera in the place of the deep link: it needs `--loopback-link-file` and `--link-host`, as it asks
the computer for a new pairing code for each try, and an emulator started with `-camera-back imagefile:CAMERA_FILE`
(`emulator -help-camera-back` lists `imagefile` from the emulator 37.3 on) with a picture in the file, which the tool
replaces with a gradient first, to measure from a screenshot which part of the picture the preview shows (it shows a
zoomed part), and then with the code drawn whole in that part, or as many times as fit over the picture where it cannot
measure it, and grants the camera to the app. `--check-plan` has the computer install the plugin `deno`
and take it away again, so it needs a computer that does not have it, such as the fake vfox of CI. `--check-palette`
presses Ctrl+K, types, and switches the language of the screens of the app to Chinese and back (the setting of the
app, not that of the computer); it needs the Android of the emulator to know `input keycombination` (Android 12 on),
or it opens the palette with the button of the header and says so in a warning. Each check says `START` at the start
of a line of the output (`live scan:`, `plan:`, `palette:`), and then `PASS`, or `FAIL:` and why. A check that fails does
not keep the ones after it from running: where the camera pairs nothing, the phone is paired with the deep link
instead, and the run ends with all of what failed.

The tool acts on the one emulator that `adb devices` lists, and names it in every command of adb, so that a device
that is attached meanwhile is not the one that it changes; another device, a phone among them, only where
`--device SERIAL` names it. What a run switches of the system, the WiFi and the mobile data (`--mobile-network`), the
theme (`--pictures`), the weight of the text (`--check-back-after-recreation`) and backups (`--check-restore`), is read
before the first change and put back as it was when the run ends, also when it fails or is interrupted with Ctrl-C or
SIGTERM, which ends it with the status 130 or 143.

Where that emulator ends under the run, as the process of an emulator of CI does when it crashes, the tool does not wait
for the screens that it was waiting for. A command of adb that fails as one on a missing device does (`device
'emulator-5554' not found`, `device offline`, `error: closed`, or one that did not end in time) is followed by two looks
at the device, two seconds apart (`adb get-state`, and a command run on it), and where it is gone both times the run ends
with `the emulator no longer answers`. Every command after that fails at once without being run, the next wait leaves
the run, nothing is put back on a device that is not there, no check after the one that it was in runs (the pairing by
the camera does not fall back to the link either), and the log of the device is read for 20 seconds at most, where it
was two minutes. A connection that drops for a moment and is back by the second look is no loss. A device that adb lists
and that runs no command, as one that froze, is found after one command that does not end, which takes two minutes.
`phone-memory.sh` and `phone-flows.sh` read the error as an emulator that broke and run on a new one (see
[the packaging page](packaging-android.md#continuous-integration)).

With `--pictures DIR` a run takes the pictures of the guide to the phone app too, in the paired session,
the ones that open pages after the paired line is read ([Screenshots](contributing.md#screenshots)).

The paired line is for diagnosis. Its numbers do not compare with the desktop table either: they
come from `dumpsys meminfo` on an emulator, where the desktop table reads `smaps_rollup` on a
computer. Compare the rows of one report with each other.

Why the phone reads 162 MB of RSS where the desktop reads 50 is in the report of one paired reading (the run for `f8df1ca`,
2026-12-14, `meminfo-paired.txt`, 52 MB of PSS and 183 MB of RSS). Of the 183 MB of RSS, about 130 MB are files that Android maps
for every app and shares with the others, which PSS counts by a share: the libraries of the system (`.so mmap`, 43 MB of RSS,
2.5 of PSS), the framework (`.jar mmap`, 38 MB and 1.6), its images (`.art mmap`, 25 MB and 1.2; `.oat mmap`, 11 MB and 0.5) and the
Java heap of the zygote that the app was forked from (10 MB of RSS, 3 of PSS). What the app has of its own is in the PSS: the native
heap 14.6 MB, which holds the frame that the emulator draws on the processor (a window of 1080 × 2400 is 10 MB), what the runtime of Go
maps (`Unknown`, 15 MB), and its program (`.apk mmap`, 8.2 MB). So the phone's own memory is the 52 MB of PSS, 6 MB above the desktop's 46,
where the RSS is no measure of it; the frame of the processor is a cost of the emulator, which a phone with a GPU does not pay.

#### The renderer of the emulator

The emulators of the memory run, of the plan session and of the guide's pictures draw with lavapipe (`-gpu lavapipe`), under which
OpenGL ES, which the app uses, is drawn by ANGLE. The emulator that shows a picture as its camera (`-camera-back imagefile:FILE`)
still draws with SwiftShader's OpenGL ES renderer (`-gpu swiftshader_indirect`), with which the camera was read. The memory run drew
with SwiftShader until 23 December 2026, and the process of the emulator ended with SIGSEGV in its `RenderThread` in six of the nine
sessions of that day's runs, each time after the memory had been read, in the checks that follow it (the dialog, the map of what is
in use, the registry). The job failed in two of the five runs, where the run on a new emulator ended the same way. The core dumps
of CI name the same modules and the same kind of stack as [the report to Google](https://issuetracker.google.com/issues/583903265)
of a crash of the emulators of 37.x under SwiftShader's OpenGL ES renderer, which the reporter had in none of 234 page loads
under lavapipe or under ANGLE on SwiftShader's Vulkan, and Google advises lavapipe.

The memory of the app does not depend on the renderer. In a run started by hand on 22 December, on one build, the first cold start of
the memory run (SwiftShader) read RSS 162 MB and PSS 37 MB, and the first cold start of the emulator of the pictures (lavapipe) read
RSS 161 MB and PSS 37 MB. The first run of CI with lavapipe in the memory run itself, on 23 December, passed at its first attempt (the
step that runs the session again was skipped) and read the same as before: the median of five cold starts RSS 158 MB and PSS 35 MB,
and the paired app RSS 177 MB and PSS 50 MB.

#### The phone app at rest

Once the window has drawn no frame for two seconds, the app returns to the system what the frames left in
the Go heap, as the desktop application does (`restAfterFrames` in `mygo/phone/screens`). On CI's emulator on
2026-12-05, left alone for 270 s after the checks of the memory run, it held 66.5 MB of PSS with this and
72.2 MB without, and 56.6 against 58.0 MB right after the four tabs (means of three runs with it and two
without); the runtime of Go returned nothing of it in those minutes. Android making the activity again forty
times in a session did not grow what the heap held live after a collection, 6.2 to 6.3 MB.

The pages of the program go back at the same moment (`returnMemory` in the same file, which calls
`mygo/phone/internal/programpages`). The library of the app is one file of 18 MB that Android maps from the APK.
A start runs the initialization of every package and draws the first screens, which reads code, types and
tables all over the file, and the system maps 64 KB around each page that a read takes, so at the first screen
the mapping was resident nearly all of it: `.apk mmap` held 16.3 MB of PSS in a cold start, where the app reads 3
to 5 MB of it at rest. Those are pages of a file that nothing has written. The system keeps them in its page cache
and drops them from the mapping of the process when it is asked to (`madvise` with `MADV_DONTNEED`), and the app
reads them again from the cache where it needs them. The app asks that, once it rests, for the mappings of its own
file that cannot be written through and hold no page that the process copied, in memory or in swap, which it reads from
`/proc/self/smaps`, which took 17 to 200 ms in the background of CI's emulator when it was tried, and the heap is returned after it, since the
reading leaves garbage. Two mappings qualify, the code and the read-only data, 13.3 to 13.6 MB at the first rest of
a start. The tables that the linker relocates (`.data.rel.ro`, `.data`) are copies of pages that the process made,
and giving them back would bring back the pages of the file as they were before the linker changed them, so a
mapping with a page of the process is left alone; a test holds that, and fails when the check is taken out.

On CI's emulator on 2026-12-06 the five cold starts of the run for `f8194b9` read 35 to 40 MB of PSS, median 35, and 158 to
165 MB of RSS, median 159, where those of the run for `83b5511`, before, read 44 to 46 MB, median 45, and 168 MB. In the starts that
had settled `.apk mmap` held 6.1 to 6.4 MB of PSS, against 16.3, and Code 8.2 to 8.5 MB, against 18.5; the
first start of the session read 40 MB, with `.apk mmap` at 9.1 MB. The paired app, with the four tabs visited, read
49 MB against 56.

With mygo 1.0.0-beta.8, on CI's emulator on 2026-12-09, the five cold starts of the run for `cbbf58f` read 40 MB of
PSS each and 163 to 165 MB of RSS, median 163, and the paired app 55 MB of PSS; the report of memory in pull
requests reads the cold start 5 MB above `main`, which is at its threshold of a change.

What this is, and is not. The pages stay in the page cache of the system until it needs the room, so no memory of
the phone is freed at that moment. What falls is what the process maps, which PSS and RSS count, which the report of
memory in pull requests compares, and which the system may take back at once where it needs the room; the app pays
for it with the page faults of the pages that it reads again.

#### The motion of the chrome

The chrome of the phone app moves by poses and not by styles ([the chrome of the phone app](design-system.md#the-chrome-of-the-phone-app)):
the phone draws no transition (`Theme.Transitions` is off), so an element that moves does so by its live pose, which restyles and
lays out nothing and makes no layer (a page or a view that arrives where the processor draws the window does so by its offset,
`kit.MoveBy`, which lays it out again and makes none either), and the window asks for no frame once the spring is at rest. The tests of `mygo/phone/screens`
step the clock 16 ms at a time and count what the window made:

| Motion | Layers while it moves | Frames drawn once it is over |
| --- | --- | --- |
| The page of a tab sliding in | 0 | 0 |
| The preview of the camera opening, and going | 0 | 0 |
| The code popping and flying, until it lands | 0 | 0 |
| The check of a pairing | 0 | 0 |
| A card that is held, and let go | 0 | 0 |
| The form of the pairing screen, as it is shown | one for each of its parts, for as long as that part fades (four on a first start) | 0 |

The dialog that opens as the code lands, and the one that the check is drawn in, make the kit's own layers (about 1.3 a frame while a
dialog opens, none after). The preview of the camera makes none because its room grows and what it holds is clipped to the room: the
native view is laid out at its own size and the window places it clipped and moved. An open palette draws two frames a second, for the
caret of its field, and none once it is closed.

The words keep their size, as the rule of dialogs and menus has it ([the surfaces and the memory](#the-surfaces-and-the-memory)), but
for two scales. A card that is held shrinks to 0.97, and its few texts are drawn at that size while the finger is down: one more size
of the glyph atlas, a few KB. The preview narrows along one axis, from the width of the button of the photo, in a window wide enough for
the three buttons to sit in a row (on a phone they stack, its scale is 1 and it only moves). The toolkit draws a text at the size of the
largest stretch of its transform, which for a narrowing is 1, so the atlas takes only the one size that the spring asks for in the
frames in which it goes 1 % past the width of the preview.

What the frames cost, on the software renderer of the tests at 360 dp, best of three runs on a shared machine: the preview opening 7 ms at
the median and 9 ms at the 95th percentile, the slide of a tab 6 and 8, the code popping and flying 4 and 6, the form coming in 3 and 5, a card
held 3 and 5 (budgets: 8 and 16); the preview and the slide take 10 ms at the median at 1280 dp, which no phone has. A frame at rest
allocates nothing (the pairing screen and the settings tab, 0.0 allocations); a frame in which the room of the preview grows allocates
27 times and 6 KB, which is the layout of the room.

#### The first screen, against the client it replaced

The readings below are those of the app as it was at the switch, before it gave back the pages of its program
(see [the app at rest](#the-phone-app-at-rest)); the last paragraph says what it reads now.

One cold start of an emulator is a poor reading. In the runs of CI that kept their number, the first
screen of the phone app read between 29 and 49 MB of PSS (nine runs of its branch, whose code changed
little in between, one start each, before `--cold-runs`), and the Kotlin client that it replaced
between 26 and 37 MB (eighteen runs of `main` before this change, one start each):

| PSS in MB, one start per run | Runs | Lowest | Median | Highest |
| --- | ---: | ---: | ---: | ---: |
| The Kotlin client, on `main` before this change | 18 | 26 | 31.5 | 37 |
| The phone app | 9 | 29 | 46 | 49 |

Eight of the nine readings of the phone app are above the highest of the eighteen of the client, so
the 14.5 MB between the medians is not noise: at its first screen the process of the phone app holds
about 15 MB more than the client's did. The two apps run one after the other on one emulator (four
starts of the client and six of the phone app, medians, in MB) read as follows, and the table says
where the difference is:

| MB | Client | Phone app | Difference |
| --- | ---: | ---: | ---: |
| Java heap | 4.9 | 5.6 | +0.7 |
| Native heap | 11.1 | 16.4 | +5.3 |
| Code | 9.1 | 17.1 | +8.0 |
| Stack | 0.4 | 0.5 | +0.1 |
| Private other | 2.0 | 6.9 | +4.9 |
| System | 8.3 | 4.7 | −3.6 |
| **PSS** | **36.0** | **51.2** | **+15.3** |
| RSS | 167 | 178 | +10.5 |

(The differences are those of the medians before rounding, so they are not always those of the
numbers printed.) The pages of the Go program (Code) and its heap (Native heap) are most of the difference. In that
run five of the six starts of the phone app read 51.1 to 51.4 MB of PSS and one read 46.8 MB, so the
median of several starts is steadier than a start, which is why the line is one. In CI the five
starts of one session read 44 to 48, 31 to 50, 31 to 48, 34 to 51 and 28 to 50 MB of PSS in the five
runs of this branch that took five, and the medians were 44, 44, 46, 40 and 43 MB.

What the comparison leaves out. The client was measured at its first screen only, and no process
of a web page was running then (`ps` showed the `webview_zygote` and `webview_service` of the
system and no renderer). A paired client shows its page in a WebView, whose renderer is a process of
its own, and no run of `main` before this change measured a paired client, so what the two apps cost in use is not
known. And the emulator is x86_64 and draws with software, where a phone is arm64 and has a GPU.

Since the app gives back the pages of its program once it rests, its first screen reads like the client's: the five cold starts of the
run for `f8194b9` read 35 to 40 MB of PSS, median 35, against the 26 to 37 MB, median 31.5, of the client's single starts of `main`,
and the 36.0 MB of the one session in which the two ran one after the other. What remains of the 15 MB, 3.5 MB between
the medians, is inside the spread of the client's own readings. The table of the categories above, for the app as it is: `.apk mmap` 6.1 to 6.4 MB
where it was 16.3, Code 8.2 to 8.5 MB where it was 18.5, and the other categories as they were within 1 MB.

#### What a start holds, measured on a computer

The emulator reports the sum and not its parts, so the parts were measured on a Linux build of the same program
(`go build -trimpath ./phone`). The library of Android has another backend of mygo in the place of `internal/linux`, so
the proportions below carry over and the figures do not. None of it was measured on an emulator or a phone: what
it means for the PSS of `apk-cold` is for the `emulator` job to show.

- **The heap.** Run under `xvfb-run` with `GODEBUG=memprofilerate=1`, the app wrote its heap 12 seconds after the
  start, after a collection, at the pairing page: 2.0 MB live, 3.9 to 4.1 MB in use and 11.1 to 11.3 MB obtained from
  the system, against the 6.2 MB that a paired session on Android holds live. The heap is not where the 15 MB are.
  The largest holders were the glyph atlas of mygo (256 KB), the contexts that its engine pools (144 KB), the
  patterns that the packages compile when they start (143 KB), the polygons of the shapes (96 KB), the translations
  of the phone (93 KB) and the tables of the Reed–Solomon code of the QR reader (90 KB).
- **What the initializations allocate.** `GODEBUG=inittrace=1` lists 148 of them, which allocated 1.31 MB in
  8,400 allocations, most to be freed again: `ui/shapes` 399 KB, the translations of the phone 225 KB, the pattern of
  a pairing token 116 KB (a repetition of up to 128 characters compiles to some two hundred instructions),
  `core/shells` 105 KB, the QR reader 90 KB, `core/profile` 60 KB, `core/vfox` 58 KB, and the tables of the
  character sets that the QR reader names 53 KB.
- **The library.** Stripped, `.text` is 7.7 MB, `.gopclntab` 5.3 MB, the type data 1.7 MB, `.rodata` 1.0 MB and
  `.noptrdata` 0.9 MB. In code, the engine of the interface of mygo is 1.1 MB, the screens of the phone 0.55 MB, the
  runtime 0.46 MB, `crypto/tls` 0.24 MB, the pictures 0.20 MB, `net/http` 0.17 MB and the JSON codec 0.15 MB. About
  0.65 MB of the data are the tables of the Chinese, Japanese and Korean character sets that the QR reader links
  through `golang.org/x/text`, which a pairing link, being ASCII, never reads. The program also embeds all of
  `mygo/assets`, 480 KB, of which the phone reads only the icons; the profiles of the plugins, the translations of the
  desktop and the licenses, 380 KB, ride along. These are pages of a file that nothing reads, so they count in the
  PSS only where a start touches them or the system reads around what it touches; whether they do is for the
  report of the emulator to show.

Two things changed because of this. The pattern of a pairing token is a loop, so the start no longer allocates 116 KB for
it nor keeps its 39 KB program; and `Register` no longer keeps the list of the keys that only the tests read. The
live heap at the pairing page went from 2.02–2.03 MB to 1.95–1.96 MB (three runs each; 57 KB less in the exact
profile), and the allocations of the initializations from 1.31 MB in 8,400 to 1.17 MB in 6,692. That is a small part of
a PSS of 44 MB, and the change is not expected to show in `apk-cold`.

What was looked at and left, with what each is worth on the Linux build:

| Candidate | Worth | Why it was left |
| --- | --- | --- |
| Build the app with `-tags nethttpomithttp2` | 380 KB less file: 150 KB of code, 140 KB of `.gopclntab`, 60 KB of types. The transport of the phone never speaks HTTP/2, and the linker cannot drop the code of it. | The tag belongs in the `GOFLAGS` of every build of the app, the measured one and the released one alike, which is a change of the workflows. It is for a run of CI to try, alternating the two builds in one emulator session, as the starts of one session read up to 22 MB apart. |
| The icons in a package of their own | 380 KB of embedded files that the phone never reads. | It changes `mygo/assets`, how the desktop loads its icons and `vfxtool prepare`, all shared with the desktop. |
| The initializations of `ui/shapes`, `core/shells`, `core/profile` and `core/vfox` | 399, 105, 60 and 58 KB allocated at the start of every build; the heap keeps 96 KB of the shapes and about 70 KB of the patterns of the other three. | The packages are shared with the desktop, and a change belongs where they are used. |
| The character sets of the QR reader | 0.65 MB of the file. | It needs a copy of the reader without them. |

Nothing here is the gap by itself: most of it is the mapped library and the memory of the runtime, which the emulator reports as Code and
Private other. The mapped library is what the app gives back once it rests (see [the app at rest](#the-phone-app-at-rest)).

## How it is measured

`vfxtool measure` measures the application:

1. It starts the end-to-end build of the application (`vfxtool build --e2e`, see
   [above](#results)) on the current display, with a new, empty home directory and
   the fake vfox of [`shared/fixtures`](../../../shared/fixtures), which replays
   captured output (so no real vfox runs).
2. It waits for the Home page and for 3 seconds more, so that the application has
   loaded what it loads when it starts (by then the water of the map of the overview has
   flowed in and come to rest), and adds up `Rss` and `Pss` from `/proc/<pid>/smaps_rollup` for the
   application and every process below it.
3. It opens the available versions of Node.js through the elements of the window
   (the automation plugin of mygo), waits for the 885 versions and for 3 seconds, and
   measures again.

The binary that is measured has to lie on a disk. On a tmpfs, as `/tmp` often is, its pages are
swapped out when the machine is short of memory, and a mapping of which a page is in swap is left
alone when the application takes the pages of its files out of its mappings: the Versions page then
read 20 MB more than from a disk (on 2026-12-11).

The sizes are in MiB, which the tool calls MB. The `measure` task of the sandbox runs
all of this in Docker (`vfxtool sandbox measure`, which needs
nothing but Docker); the numbers above come from a WSL2 host with 16 logical CPUs.

## Reading the numbers

- **RSS and PSS.** RSS counts every page that a process has in memory, including
  those it shares with other processes, so the RSS of several processes counts a
  shared page several times. PSS divides each shared page among the processes that map it, so the
  sum is what the application uses. Compare PSS.
- **No GPU.** The virtual display has no GPU, so everything that draws with OpenGL
  or Vulkan uses the software rasterizers of Mesa (llvmpipe, lavapipe), and their
  memory, with that of their compiler (LLVM), ends up in the measured process. The
  application draws on the processor instead, has GTK draw with Cairo, and keeps GDK
  from OpenGL and Vulkan: a GDK that opens an OpenGL or a Vulkan connection maps a
  driver of Mesa, and with the software drivers of Mesa their compiler LLVM, which
  is more than the application takes (with mygo 0.11.1 and GTK 3, the same build took
  about 78 MB of PSS on the Home page when GDK opened OpenGL, and about 43 MB when it
  did not, with every other setting equal). An interface this size does not need the
  GPU, and the memory does not depend on the driver of the machine. On a machine with
  a GPU the numbers may differ; measure there when it matters.
- **What a number counts.** PSS and RSS count the pages that a process maps. The application takes the pages
  of files that it does not run out of its mappings ([the pages that a start ran once](#the-pages-that-a-start-ran-once)),
  so its number is lower than what the computer holds for it: those pages stay in the page cache until the
  system needs the room. The number of the process falls by it, which is what a task manager shows and
  what the report compares, and the number of the computer does not. The rows of mygo 0.11.1 and of the
  phone app before it gave back its pages count the pages that a start ran once; compare them with that in mind.
- **A median per row.** The row of the table is the median of nine runs of the same build, and
  the Home page of mygo 1.0 varies by 10 MB of PSS between them (48 to 58), where the page of
  the versions varies by 0 (40 in each): small differences on the Home page mean little. With
  mygo 0.11, identical code varied by at most 1 MB of PSS on either page in CI (see below).
- **One snapshot at a time.** The numbers of the same code change from one
  snapshot to the next: measured again in sandbox images built from the Ubuntu
  archive of a later day, the same build may take a few MB more or less. Compare
  the rows of one snapshot, as this table is.
- **What is not in them.** Only the process tree of the application is measured: the
  X server, the session bus and the desktop portal are not, and neither is vfox,
  which is the fake one here, so a real command adds the process of vfox while it
  runs.

## Memory in pull requests

A pull request that rebuilds the application gets one comment with its memory: the
table [above](#results) with the difference from `main` next to the PSS. A new
commit replaces that comment instead of adding another one.

- The workflow of the implementation ([`mygo.yml`](../../../.github/workflows/mygo.yml))
  runs `vfxtool measure` ([How it is measured](#how-it-is-measured)) and
  uploads the lines that it prints as the artifact `memory-mygo`. `vfxtool measure`
  writes them to the file named in `VFOX_PLUS_MEASURE_OUTPUT` as well. The same
  workflow's `measure-remote` job uploads `memory-lightweight` and `memory-lightweight-private`, and the
  `emulator` job of [`phone.yml`](../../../.github/workflows/phone.yml) uploads
  `memory-android`; the comment renders them as the [Beyond the desktop](#beyond-the-desktop)
  sections below the table.
- [`memory.yml`](../../../.github/workflows/memory.yml) starts when the `mygo` or the `phone`
  workflow ends and runs `vfxtool memory-report`. It compares
  the artifact of the pull request with the latest run of the same workflow on
  `main` and writes the comment. The workflow runs in the context of `main`, which
  is what lets it comment on pull requests of forks, and it reads nothing but two
  lines of numbers from the artifact. If its token cannot write the comment, the
  run only warns, and the report is in its summary.
- The report is the code of `main`, so a change to `vfxtool memory-report` shows in the comments of the pull
  requests whose runs end after it is merged; until then a pull request keeps the report of `main`.
- The numbers are not those of the table above. They come from the runners of GitHub and
  from one run, not from Docker on a WSL2 host. Compare the rows of one comment with each
  other and with `main`, not with this page.

### The noise

The same code does not use the same memory in every CI run. The resident and the proportional memory move with
the state of the window when it closed and with the pages of files that the system takes back, so the report
judges them as follows:

- The desktop table: a difference counts as a change, and is printed in bold, only when it is more than 5 MB and
  more than 5% of the number on `main`. Comparing runs of identical code of mygo 0.11, the Home and the Versions PSS
  never differed by more than 1 MB (2.4 % of the lowest number on the Home page; 0 MB with the versions listed).
  With mygo 1.0 the Home PSS of nine runs of one build, in the sandbox, differed by 10 MB (48 to 58, 21 % of the
  lowest number; 92 to 99 before the pages of files were unmapped), more than the threshold of the report, and the
  versions PSS by 0 MB: a change of the Home PSS of 5 to 10 MB may be none.
- The lightweight mode: only the private memory is judged, and a difference counts as a change only when it is more
  than the larger of 1 MB and 5 % of the number on `main`. The resident and the proportional memory are shown with
  their difference, without bold. On CI, ten runs of one build read the private memory of each point within 0.29 MB
  of one another, and the six runs of `main` since the number is read, of six commits, within 0.27 MB.
- The phone app: the line is the median of five cold starts, and a difference counts as a change
  only when it is more than the larger of 5 MB and 10 % of the number on `main`. In nine runs of
  one start each, on a branch whose code changed little in between, the first screen read from 29 to
  49 MB of PSS ([the table](#the-first-screen-against-the-client-it-replaced)); the five readings of
  each run are in the artifact `phone-e2e-android`.

The number of processes never varied, so a different number is a change too. The sample is small: if the comment
reports a change that the commit cannot have caused, measure how much identical code varies again and adjust
`MinChangeMB` and `DefaultTolerance` (`Tolerances` for one implementation only), `androidNoise` for the phone app, or
`MinPrivateChangeKB` and `PrivateTolerance` for the lightweight mode, in `vfxtool memory-report`.

### Using it

- The artifacts expire after 90 days. Without a run on `main` for that long,
  the report has "no baseline" until the workflow runs on `main` again.
- `gh workflow run memory.yml -f pull_request=<number>` writes the report of an open pull
  request again. To only see it, run it with `--dry-run`:

  ```sh
  GH_TOKEN="$(gh auth token)" vfxtool memory-report --dry-run \
    --repository version-fox/vfox-plus --pull-request <number> \
    --implementations "mygo"
  ```

- The tests of the tool run in the `Repository` workflow:
  `go -C shared/tooling test ./...`.

## Updating this page

When the memory changes noticeably, run
`vfxtool sandbox measure`, copy the lines of
`dist/sandbox/mygo/measure/memory.txt` into the table, where the PSS comes before
the RSS, and into the Memory section of the README of the implementation. When the
sandbox images are built again, measure again, so that the table stays one
snapshot (see [Reading the numbers](#reading-the-numbers)).
