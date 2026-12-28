/*
 * Copyright 2026 Han Li and contributors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// The projects are awake when they are touched (docs/en/dev/design-system.md#awake-on-touch), as the desktop's and the phone's pages of
// them are (mygo/ui/pages/living.go, which holds these numbers too, and the tests of both keep them equal):
//
//   - the rows of a list come in one after the other, the first eight, as the data arrives (`enter`), and a row that comes later
//     drops into its place from the button that added it (`dropRow`), or rises into it where no button did; a row that goes from the
//     list of the projects folds away where it was, as the page's own lists fold their rows, though the page has forgotten them;
//   - the tile of a project breathes as the pointer comes onto its row or moves over it, or the keyboard touches it, and for the tail
//     after the last touch, though the pointer stays (a pointer that rests is no touch); it leans out of the row (rises and grows a
//     little) while the pointer is over it, and sinks and turns while the row is pressed, and rests, leaned out, with no frame asked for;
//   - the large tile at the head of the page of a project is alive by itself (`headTile` of ui.ts): it is awake for its entrance and as the pointer
//     comes onto it or moves over it, leans out while the pointer is over it, and rests with no frame asked for once the tail is over, as the
//     desktop's tile that is in no row does (pages.Tile); it is not pressed, and does not shake;
//   - the tile of a project that misses tools shakes once, on the fast spatial spring, as it is first seen (`shake`);
//   - the version of a tool rolls to the one that replaces it (`rolled`).
//
// Nothing runs at rest. A motion that plays once is a Web Animation, whose keyframes are the spring itself (spring-frames.ts), which the
// compositor draws with no script; the breath, whose amplitude follows the clock of the tile, is driven by an `AwakeLoop` that asks
// for a frame only while a tile is awake, and for none once the last tail is over. A hidden page and a window that has lost the focus
// stop it at once; a person who asks for less motion sees every row in its place and every tile still. The springs are those of
// SPRINGS, with no easing of its own.

import { noChange } from "lit-html";
import { Directive, directive, PartType, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { Awake, AwakeLoop, browserHost, WEB_TAIL, type AwakeHost, type Pulse, type Touch } from "./awake";
import { stableHash } from "./dom";
import { breath, breathPhase, count, enter, LIFT_RISE, settleTime, staggerDelay } from "./motion";
import { SPRINGS, step, type Spring } from "./spring";
import { clamp01, eased, px, round, springFrames, timeOf, type Rect } from "./spring-frames";
import { AVATAR_ENTRANCE } from "./surfaces";
import { lessMotion } from "./transition";

// ---------------------------------------------------------------------------------------------------------------------
// The numbers of the desktop (mygo/ui/pages/living.go), one per line: the Go tests read this file.

/** How much larger a tile is while the pointer is on its row, as a share of its size. */
export const TILE_LEAN_SCALE = 0.04;
/** How large a tile that is pressed is, as a share of its size, and how far it turns, in degrees. */
export const TILE_PRESS_SCALE = 0.92;
export const TILE_PRESS_TURN = 12;
/** How far the first kick of a shake pulls a tile to the side, in pixels, and how far it turns it, in degrees. */
export const SHAKE_REACH = 4;
export const SHAKE_TURN = 6;
/** How long each kick of the shake lasts before the next one, in milliseconds. */
export const SHAKE_STEP = 70;
/** How large a row that drops in from a button is as it leaves it, as a share of its size. */
export const DROP_SCALE = 0.6;
/** How far below its place a row rises as it comes in where no button added it, in pixels. */
export const DROP_RISE = 12;
/** The targets of the shake, one for each SHAKE_STEP, in shares of SHAKE_REACH and SHAKE_TURN: to one side, to the other and back. */
export const SHAKE_KICKS: readonly number[] = [1, -0.8, 0.5, -0.25, 0];

/** How long a place that a button was pressed at is kept for the row that it adds, in milliseconds. */
export const DROP_EXPIRY = 20_000;
/** The frames a second that the tiles ask for while they are awake: a press and a lean follow a finger, which a half of that would trail. */
const TILE_RATE = 60;
/** The longest that a frame moves a spring by, in seconds: a frame that comes late, after the page was hidden, does not fling a tile. */
const MAX_STEP = 0.1;

/** What holds the rows of the pages that are awake, and what is alive in them. */
const ROWS = "[data-living]";
const TILE = ".ptile";
/** The lists whose rows come in, and the lists whose rows are dropped in. */
const LISTS = "#projectList, #toolList, #groupList, #groupMembers, #groupVersions, #suggestionList";
const ARRIVING = ".nrow.arriving";
/**
 * The list of the projects, whose rows that come and go while it is shown are seen as they are made in the document. The page forgets
 * what its lists drew each time that its route changes (main.ts), and a project that is added is opened at once and a project that is
 * removed leaves its page, so that the row that comes or goes is drawn by what no one knows is a change: it is here that it is seen.
 */
const WATCHED = "#projectList";

// ---------------------------------------------------------------------------------------------------------------------
// The shake

/** How long the shake of a tile lasts, in milliseconds: the kicks, and the time that the spring takes to settle after the last. */
export function shakeDuration(): number {
  return (SHAKE_KICKS.length - 1) * SHAKE_STEP + settleTime(SPRINGS.fastSpatial) * 1000;
}

/**
 * How far a tile that shakes is from its place `seconds` after the first kick, as a share of SHAKE_REACH (and of SHAKE_TURN): each kick
 * is a new target of the fast spatial spring, SHAKE_STEP after the one before, and the spring takes over from where it is, at the speed
 * that it has, so that the tile is pulled to one side, to the other and back, a little less each time. Exactly 0 once it is over.
 */
export function shakeAt(seconds: number): number {
  if (!(seconds > 0)) return 0;
  if (seconds * 1000 >= shakeDuration()) return 0;
  const spring = SPRINGS.fastSpatial;
  let place = 0;
  let speed = 0;
  let time = 0;
  for (let kick = 0; kick < SHAKE_KICKS.length && time < seconds; kick++) {
    const last = kick === SHAKE_KICKS.length - 1;
    const end = last ? seconds : Math.min(seconds, ((kick + 1) * SHAKE_STEP) / 1000);
    const [away, velocity] = step(spring, place - SHAKE_KICKS[kick], speed, end - time);
    place = SHAKE_KICKS[kick] + away;
    speed = velocity;
    time = end;
  }
  return place;
}

/**
 * Has the tile shake once: it waits for its row to settle (the default spatial spring, after the rows before it have set off), is
 * pulled to one side, to the other and back by the kicks of SHAKE_KICKS, and rests. It moves `transform` alone, which the breath of the
 * tile (its own `scale`, `rotate` and `translate`) does not touch. It plays nothing, and gives none, for a person who asks for less
 * motion and for a browser that does not animate.
 */
export function shake(tile: HTMLElement, index = 0): Animation | undefined {
  if (lessMotion() || typeof tile.animate !== "function") return undefined;
  const duration = shakeDuration();
  const delay = settleTime(SPRINGS.defaultSpatial) * 1000 + (staggerDelay(index) ?? 0);
  return tile.animate(
    springFrames(duration, (seconds) => {
      const at = shakeAt(seconds);
      return { transform: `translateX(${px(at * SHAKE_REACH)}) rotate(${round(at * SHAKE_TURN, 3)}deg)` };
    }),
    { duration, delay },
  );
}

// ---------------------------------------------------------------------------------------------------------------------
// The drop

/** Where a button was as it was pressed, for the row that it adds, and when. */
const places = new Map<string, { box: Rect; at: number }>();

/**
 * Says that the row that is made for `key` (`project:` and the folder of a project, `member:` and the folder of a member of a group)
 * drops from where `button` is now: what adds the item says so as it is pressed, before the row is made, and the button may be gone by
 * the time the row comes (that of a suggested folder goes with its row, the sheet that holds another one closes).
 */
export function dropFrom(key: string, button: Element | null | undefined, now = performance.now()): void {
  if (!button || typeof button.getBoundingClientRect !== "function") return;
  const box = button.getBoundingClientRect();
  if (!(box.width > 0) || !(box.height > 0)) return;
  places.set(key, { box: { left: box.left, top: box.top, width: box.width, height: box.height }, at: now });
}

/** Where the row for `key` drops from, and none where no button added it or the place is old: a place is taken once. */
export function takeDrop(key: string, now = performance.now()): Rect | null {
  const found = places.get(key);
  places.delete(key);
  return found && now - found.at < DROP_EXPIRY ? found.box : null;
}

/** Forgets the place of the row for `key`, as the item goes: the one that an undo puts back has none and rises. */
export function forgetDrop(key: string): void {
  places.delete(key);
}

/**
 * Has a row that came after its list was shown come in from where `from` is, on the default spatial spring, which goes a little past
 * the place of the row and settles: it grows from DROP_SCALE of its size to its size as it goes, its corner on the line from the
 * middle of the button to its place, while it fades in on the default effects spring. Where there is no `from` it rises DROP_RISE
 * pixels into its place, the fade and the room that it grows into being the style sheet's (.nrow.arriving). It plays nothing, and gives
 * none, for a person who asks for less motion.
 */
export function dropRow(row: HTMLElement, from: Rect | null): Animation | undefined {
  if (lessMotion() || typeof row.animate !== "function") return undefined;
  const spatial = SPRINGS.defaultSpatial;
  const effects = SPRINGS.defaultEffects;
  const duration = timeOf(spatial, effects);
  if (!from) {
    return row.animate(
      springFrames(duration, (seconds) => ({ transform: `translateY(${px(DROP_RISE * (1 - eased(spatial, seconds)))})` })),
      { duration },
    );
  }
  const inner = row.querySelector<HTMLElement>(".item") ?? row;
  const to = inner.getBoundingClientRect();
  // The row is scaled from its corner, which is where the layout puts it as the room that it grows into opens: the middle of what is
  // drawn is the middle of the button as it sets off, and the middle of the row as it ends.
  const dx = from.left + from.width / 2 - to.left - (DROP_SCALE * to.width) / 2;
  const dy = from.top + from.height / 2 - to.top - (DROP_SCALE * to.height) / 2;
  const flight = row.animate(
    springFrames(duration, (seconds) => {
      const at = eased(spatial, seconds);
      return {
        transform: `translate(${px(dx * (1 - at))},${px(dy * (1 - at))}) scale(${round(DROP_SCALE + (1 - DROP_SCALE) * at, 5)})`,
        transformOrigin: "0 0",
        opacity: round(clamp01(eased(effects, seconds)), 4),
      };
    }),
    { duration, fill: "backwards" },
  );
  return unclipped(row, flight);
}

/**
 * Has what a row holds seen outside the room that it grows into, for as long as `flight` plays. The style sheet clips the row to its
 * room (.nclip), which is a strip at the start; a row that flies from a button is to be seen whole all the way, and clipped as before
 * once it has come (or the flight was cancelled).
 */
function unclipped(row: HTMLElement, flight: Animation): Animation {
  const clip = row.querySelector<HTMLElement>(".nclip");
  if (!clip) return flight;
  clip.style.overflow = "visible";
  const clipped = (): void => {
    clip.style.removeProperty("overflow");
  };
  flight.finished?.then(clipped, clipped);
  return flight;
}

// ---------------------------------------------------------------------------------------------------------------------
// The version that rolls

class Rolled extends Directive {
  constructor(info: PartInfo) {
    super(info);
    if (info.type !== PartType.ELEMENT) throw new Error("rolled() belongs on an element: <span ${rolled(text)}></span>");
  }

  render(_text: string): unknown {
    return noChange;
  }

  override update(part: ElementPart, [text]: [string]): unknown {
    count(part.element as HTMLElement, text);
    return noChange;
  }
}

/**
 * Shows `text` in the element that it is bound to, rolled from the text that the element showed (the counter of motion.ts, which rolls
 * the places that change and leaves the others where they are): the version of a tool that changes. The element holds nothing else.
 *
 *     <span class="ver" ${rolled(tool.required)}></span>
 */
export const rolled = directive(Rolled);

// ---------------------------------------------------------------------------------------------------------------------
// The breath of the tiles

/** A value that follows the fast spatial spring to a target: where it is, and how fast. */
interface Spot {
  x: number;
  v: number;
  target: number;
}

const LEAN: Spring = SPRINGS.fastSpatial;

/** Steps a spot by `seconds`, exactly; it is at its target, and at rest, once it is near and slow. */
function follow(spot: Spot, seconds: number): void {
  if (seconds > 0) {
    const [away, speed] = step(LEAN, spot.x - spot.target, spot.v, seconds);
    spot.x = spot.target + away;
    spot.v = speed;
  }
  if (Math.abs(spot.x - spot.target) < 0.001 && Math.abs(spot.v) < 0.01) {
    spot.x = spot.target;
    spot.v = 0;
  }
}

/** What a tile that is awake has: its own clock, how far it is ahead of the others, and how far it leans and sinks. */
class Live {
  readonly clock: Awake;
  readonly lean: Spot = { x: 0, v: 0, target: 0 };
  readonly press: Spot = { x: 0, v: 0, target: 0 };
  /** The time that the springs were stepped to. */
  at = -1;
  /** What was written last, so that a frame that changes nothing writes nothing. */
  scale = "";
  rotate = "";
  translate = "";

  /**
   * A tile that is shown has the entrance of its avatar, which has no tail after it; one that a touch made (it was at rest, and the
   * pointer or a key came) has none, and the tail of the touch is what it is awake for.
   */
  constructor(
    readonly seed: number,
    entering: boolean,
  ) {
    this.clock = new Awake({ tail: WEB_TAIL, entrance: entering ? AVATAR_ENTRANCE : -1, rate: TILE_RATE });
  }
}

/**
 * Whether a spring of the tile is still on its way: it leans out or sinks, or goes back, and the frames go on until it is where it is
 * sent, whatever the clock of the tile says. The touch that sent it is a moment, and a tile that the pointer rests on is leaned out
 * and still: it asks for no frame.
 */
const settling = (live: Live): boolean =>
  live.lean.x !== live.lean.target || live.lean.v !== 0 || live.press.x !== live.press.target || live.press.v !== 0;

/**
 * The clock of the tiles that are awake, driven as one: a clock for each tile that was touched, so that a tile that the pointer left
 * goes on breathing as its own tail ends while the one that it is over is at full energy, and the region is awake as long as any tile
 * is, or leans or sinks (the Crowd of surfaces.ts, whose clocks have an entrance).
 */
class Region extends Awake {
  readonly lives = new Map<HTMLElement, Live>();

  constructor() {
    super({ tail: WEB_TAIL, entrance: -1, rate: TILE_RATE });
  }

  override advance(at: number, still = false): Pulse {
    let awake = false;
    let touched = false;
    for (const live of this.lives.values()) {
      const pulse = live.clock.advance(at, still);
      awake ||= pulse.awake || (!still && settling(live));
      touched ||= pulse.touched;
    }
    return { energy: 0, phase: 0, age: 0, awake, touched };
  }

  override awake(at: number): boolean {
    for (const live of this.lives.values()) if (live.clock.awake(at) || settling(live)) return true;
    return false;
  }

  override pause(on: boolean, at: number): void {
    super.pause(on, at);
    for (const live of this.lives.values()) live.clock.pause(on, at);
  }
}

/**
 * The tiles of the projects that are alive: each breathes (the breath of motion.ts, the shape of the avatars of the page) as the pointer
 * comes onto its row or moves over it, or the keyboard touches it, and for the tail of the web interface after the last touch, leans out
 * of its row while the pointer is over it, rises by LIFT_RISE and grows by TILE_LEAN_SCALE, and sinks to TILE_PRESS_SCALE and turns by
 * TILE_PRESS_TURN degrees while its row is pressed. It writes `scale`, `rotate` and `translate` of the tile, and asks for a frame only
 * while a tile is awake or leans, sinks or goes back: a pointer that rests on a row asks for none once the tail is over.
 */
export class ProjectLife {
  readonly region = new Region();
  private readonly host: AwakeHost;
  private loop: AwakeLoop | null = null;
  /** The tile that a press is on. */
  private pressed: HTMLElement | null = null;

  constructor(host?: AwakeHost) {
    this.host = host ?? browserHost(lessMotion);
  }

  /** How many frames the loop asked of the screen and painted, which the tests count. */
  get frames(): number {
    return this.loop?.frames ?? 0;
  }

  /** Whether a frame is asked for and not yet painted. */
  get scheduled(): boolean {
    return this.loop?.scheduled ?? false;
  }

  /** How many tiles are awake or settling. */
  get tiles(): number {
    return this.region.lives.size;
  }

  /** Whether the tile is awake or settling. */
  knows(tile: HTMLElement): boolean {
    return this.region.lives.has(tile);
  }

  private liveOf(tile: HTMLElement, at: number, entering = false): Live {
    let live = this.region.lives.get(tile);
    if (!live) {
      live = new Live(breathPhase(stableHash(tile.className + (tile.textContent ?? ""))), entering);
      if (this.region.paused) live.clock.pause(true, at);
      this.region.lives.set(tile, live);
    }
    return live;
  }

  private start(): AwakeLoop {
    const loop = new AwakeLoop(this.region, (_pulse, at) => this.paint(at), this.host);
    loop.connect();
    return loop;
  }

  private wake(): void {
    (this.loop ??= this.start()).wake();
  }

  /** The tile is shown: it is awake for its entrance, and for the tail after it. */
  adopt(tile: HTMLElement): void {
    if (this.host.reduced()) return;
    this.liveOf(tile, this.host.now(), true).clock.poke("entrance", this.host.now());
    this.wake();
  }

  /** The tile is not shown any more: it is put back as it was drawn, and asks for nothing. */
  release(tile: HTMLElement): void {
    const live = this.region.lives.get(tile);
    if (live) this.clear(tile, live);
    this.region.lives.delete(tile);
  }

  /**
   * Touches a tile for a moment: the pointer came onto its row or moved over it, or pressed it, or the keyboard touched it. The tile is
   * awake for the tail of its last touch and rests after it, though the pointer stays over its row, as the desktop's tile does: the
   * pointer that rests is no touch, and a tile that is leaned out stays so with no frame asked for.
   */
  touch(tile: HTMLElement, kind: Touch): void {
    if (this.host.reduced()) return;
    const at = this.host.now();
    this.liveOf(tile, at).clock.poke(kind, at);
    this.wake();
  }

  /** The page was touched, which a scroll does: the tiles that are awake are touched again. */
  stir(kind: Touch): void {
    if (this.host.reduced()) return;
    const at = this.host.now();
    let any = false;
    for (const live of this.region.lives.values()) {
      if (live.clock.awake(at)) {
        live.clock.poke(kind, at);
        any = true;
      }
    }
    if (any) this.wake();
  }

  /** The tile leans out of its row, or goes back. */
  lean(tile: HTMLElement, on: boolean): void {
    this.aim(tile, "lean", on ? 1 : 0);
  }

  /** The tile sinks and turns as its row is pressed, or goes back; one tile at a time is pressed. */
  push(tile: HTMLElement, on: boolean): void {
    if (on) this.pressed = tile;
    else if (this.pressed === tile) this.pressed = null;
    this.aim(tile, "press", on ? 1 : 0);
  }

  /** The press ends, where the pointer is let go or the press is taken from it. */
  letGo(): void {
    const tile = this.pressed;
    if (!tile) return;
    this.push(tile, false);
    this.touch(tile, "pointer");
  }

  // Sends a spring of the tile to a new target from where it is now, at the speed that it has.
  private aim(tile: HTMLElement, which: "lean" | "press", target: number): void {
    if (this.host.reduced()) return;
    const at = this.host.now();
    const live = this.liveOf(tile, at);
    this.stepTo(live, at);
    live[which].target = target;
    this.wake();
  }

  private stepTo(live: Live, at: number): void {
    const seconds = live.at < 0 ? 0 : Math.min(Math.max(at - live.at, 0) / 1000, MAX_STEP);
    live.at = at;
    follow(live.lean, seconds);
    follow(live.press, seconds);
  }

  private clear(tile: HTMLElement, live: Live): void {
    tile.style.removeProperty("scale");
    tile.style.removeProperty("rotate");
    tile.style.removeProperty("translate");
    live.scale = live.rotate = live.translate = "";
  }

  /** Stops what follows the page. */
  stop(): void {
    this.loop?.disconnect();
  }

  private paint(at: number): void {
    for (const [tile, live] of this.region.lives) {
      if (!tile.isConnected) {
        this.region.lives.delete(tile);
        continue;
      }
      // A tile that is leaned out of a row that the pointer is no longer over, and was not told so (the row went away or hid as the page drew
      // again), goes back. It is looked at in the frames that the tile is awake for, and a row that goes away takes its tile out of the view.
      if (live.lean.target === 1) {
        const row = tile.closest(ROWS);
        if (!row || !row.matches(":hover")) {
          this.stepTo(live, at);
          live.lean.target = 0;
        }
      }
      this.stepTo(live, at);
      const energy = live.clock.energy(at);
      if (energy <= 0 && live.lean.x === 0 && live.press.x === 0 && !live.clock.awake(at)) {
        this.clear(tile, live);
        this.region.lives.delete(tile);
        continue;
      }
      const look = breath(energy, live.clock.phase(at) + live.seed);
      const lean = live.lean.x;
      const press = live.press.x;
      const scale = String(round(look.scale * (1 + TILE_LEAN_SCALE * lean) * (1 + (TILE_PRESS_SCALE - 1) * press), 5));
      const rotate = `${round((look.turn * 180) / Math.PI + TILE_PRESS_TURN * press, 3)}deg`;
      const translate = `0 ${round(-LIFT_RISE * lean, 3)}px`;
      if (scale !== live.scale) tile.style.scale = live.scale = scale;
      if (rotate !== live.rotate) tile.style.rotate = live.rotate = rotate;
      if (translate !== live.translate) tile.style.translate = live.translate = translate;
    }
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// The page

/** What `installProjects` returns: what lives on the page, and what takes it away. */
export interface Installed {
  life: ProjectLife;
  uninstall: () => void;
}

/** What the page gives the driver: the host of the clocks (the page, its frames and its visibility), which a test replaces. */
export interface Options {
  host?: AwakeHost;
}

const rowOf = (target: EventTarget | null): HTMLElement | null => {
  const element = target as Element | null;
  return element && typeof element.closest === "function" ? (element.closest(ROWS) as HTMLElement | null) : null;
};

// The tile of a row, or the tile that is its own row: the large tile at the head of the page of a project is alive by itself.
const tileOf = (row: HTMLElement | null): HTMLElement | null => (row?.matches(TILE) ? row : (row?.querySelector<HTMLElement>(TILE) ?? null));

/** The key that a row that was added is dropped by: the project that it is, or the member of a group. */
function keyOf(row: HTMLElement): string | null {
  const item = row.querySelector<HTMLElement>(".item");
  const project = item?.dataset?.project;
  if (project !== undefined) return "project:" + project;
  const member = item?.dataset?.member;
  return member !== undefined ? "member:" + member : null;
}

/** Where the row of a list is in it, which sets off its entrance. */
function indexOf(row: HTMLElement): number {
  const nrow = row.closest<HTMLElement>(".nrow") ?? row;
  const siblings = nrow.parentElement?.children;
  return siblings ? Array.prototype.indexOf.call(siblings, nrow) : 0;
}

/**
 * Installs what the projects do of their own accord, on the document: the tiles of the rows that are alive (`data-living`) breathe
 * while they are touched, a list that comes whole has its first rows enter one after the other, a row that comes to a list is dropped
 * in from its button, and the tile of a project that misses tools (`data-missing` of its row) shakes once as it is first seen. A
 * listener of the document hears the pointer and the keyboard, and an observer of the page sees what is added, so that nothing runs
 * while nothing happens. Returns what it made, and what takes it away.
 */
export function installProjects(doc: Document, options: Options = {}): Installed {
  const life = new ProjectLife(options.host);
  const win = doc.defaultView ?? (typeof window !== "undefined" ? window : null);
  const stops: (() => void)[] = [];
  const listen = (target: EventTarget | null, type: string, listener: EventListener, capture = false) => {
    if (!target || typeof target.addEventListener !== "function") return;
    target.addEventListener(type, listener, { capture, passive: true });
    stops.push(() => target.removeEventListener(type, listener, { capture }));
  };

  // The pointer comes onto a row, moves over it, or leaves it: the tile of the row breathes for the tail of each touch, and leans out of the
  // row until the pointer leaves it. A pointer that rests on the row touches nothing, and the tile rests, leaned out, with no frame asked for.
  listen(doc, "pointerover", (event) => {
    const over = event as PointerEvent;
    if (over.pointerType === "touch") return;
    const row = rowOf(over.target);
    const tile = tileOf(row);
    if (!row || !tile || row.contains(over.relatedTarget as Node | null)) return;
    life.touch(tile, "pointer");
    life.lean(tile, true);
  }, true);
  listen(doc, "pointermove", (event) => {
    const moved = event as PointerEvent;
    if (moved.pointerType === "touch") return;
    const tile = tileOf(rowOf(moved.target));
    if (tile) life.touch(tile, "pointer");
  }, true);
  listen(doc, "pointerout", (event) => {
    const out = event as PointerEvent;
    const row = rowOf(out.target);
    const tile = tileOf(row);
    if (!row || !tile || row.contains(out.relatedTarget as Node | null) || !life.knows(tile)) return;
    life.lean(tile, false);
    life.push(tile, false);
  }, true);
  // A press sinks and turns the tile, until the pointer is let go or the press is taken from it.
  listen(doc, "pointerdown", (event) => {
    const down = event as PointerEvent;
    if (down.button !== 0 || down.isPrimary === false) return;
    const row = rowOf(down.target);
    const tile = tileOf(row);
    // A tile that is its own row is not pressed with it: there is no row to press, as the desktop's tile that is in no row is not sunk.
    if (!tile || tile === row) return;
    life.touch(tile, "pointer");
    life.push(tile, true);
  }, true);
  for (const type of ["pointerup", "pointercancel"]) listen(doc, type, () => life.letGo(), true);
  // The keyboard comes to a row or presses a key on it, which a focus that stays is no touch of.
  listen(doc, "focusin", (event) => {
    const tile = tileOf(rowOf(event.target));
    if (tile && (event.target as Element).matches(":focus-visible")) life.touch(tile, "key");
  });
  listen(doc, "keydown", (event) => {
    const tile = tileOf(rowOf(event.target));
    if (tile) life.touch(tile, "key");
  }, true);
  // The page is touched, which wakes the tiles that are awake still.
  for (const [type, kind] of [["wheel", "scroll"], ["scroll", "scroll"]] as const) listen(win, type, () => life.stir(kind), true);

  // The tiles that are seen: a tile that comes into view is awake for its entrance, and shakes where its project misses tools.
  const visible = new WeakSet<HTMLElement>();
  const watched = new WeakSet<HTMLElement>();
  const shook = new WeakSet<HTMLElement>();
  const shakeOnce = (tile: HTMLElement): void => {
    const row = tile.closest<HTMLElement>(ROWS);
    if (!row?.hasAttribute("data-missing") || shook.has(tile)) return;
    shook.add(tile);
    shake(tile, indexOf(row));
  };
  const show = (tile: HTMLElement): void => {
    visible.add(tile);
    life.adopt(tile);
    shakeOnce(tile);
  };
  const hide = (tile: HTMLElement): void => {
    visible.delete(tile);
    life.release(tile);
  };
  const view = win as (Window & typeof globalThis) | null;
  const watcher =
    typeof view?.IntersectionObserver === "function"
      ? new view.IntersectionObserver((entries) => {
          for (const entry of entries) {
            const tile = entry.target as HTMLElement;
            if (entry.isIntersecting) show(tile);
            else hide(tile);
          }
        })
      : null;
  const watch = (tile: HTMLElement): void => {
    if (watched.has(tile)) return;
    watched.add(tile);
    if (watcher) watcher.observe(tile);
    else show(tile);
  };

  // The rows that stay in a list: those that fold away, as they go, do not.
  const staying = (list: HTMLElement): HTMLElement[] =>
    (Array.from(list.children) as HTMLElement[]).filter((one) => one.classList?.contains("nrow") && !one.classList.contains("leaving"));
  const ghosts = new WeakSet<HTMLElement>();
  // The copies that are folding away, with the timer that takes each away.
  const folding = new Map<HTMLElement, ReturnType<typeof setTimeout>>();
  // Has a row that went from its list fold away where it was: a copy takes its place, which the style sheet folds as it folds the rows that
  // leave a list that remembers them (.nrow.leaving), and which is taken away once the fold is over.
  const fold = (row: HTMLElement, list: HTMLElement, before: Node | null): void => {
    if (lessMotion() || typeof row.cloneNode !== "function") return;
    const ghost = row.cloneNode(true) as HTMLElement;
    ghosts.add(ghost);
    list.insertBefore(ghost, before && before.parentNode === list ? before : null);
    ghost.setAttribute("inert", "");
    ghost.setAttribute("aria-hidden", "true");
    // It is drawn as it was, and then it leaves: the style sheet's transition goes from the one to the other.
    ghost.getBoundingClientRect();
    ghost.classList.add("leaving");
    // The fold ends on a timer, as that of the rows of the lists that remember them does (rows.ts), and not on the frames of the screen:
    // a page that is hidden is given none, and the copy stayed in the list until it was shown again.
    folding.set(
      ghost,
      setTimeout(() => {
        folding.delete(ghost);
        ghost.remove();
      }, settleTime(SPRINGS.defaultSpatial) * 1000),
    );
  };
  // The rows that came to the list of the projects while it held others arrive, and those that went while it keeps others fold away: a list
  // that is drawn whole, replaced, or emptied is no change of the rows, and none of its rows moves.
  const changes = (records: MutationRecord[]): void => {
    const added = new Set<Node>();
    for (const record of records) if (record.type === "childList") record.addedNodes.forEach((node) => added.add(node));
    for (const record of records) {
      if (record.type !== "childList") continue;
      const list = record.target as HTMLElement;
      if (typeof list?.matches !== "function" || !list.matches(WATCHED) || !list.isConnected) continue;
      const kept = staying(list).filter((row) => !added.has(row));
      if (!kept.length) continue;
      // Rows that came to the list in the same change as one that went, are what the list is drawn anew with.
      let grew = false;
      added.forEach((node) => {
        if (node.parentNode === (list as Node)) grew = true;
      });
      record.addedNodes.forEach((node) => {
        const row = node as HTMLElement;
        if (row.nodeType === 1 && row.classList?.contains("nrow") && !row.classList.contains("arriving") && !row.classList.contains("leaving")) {
          row.classList.add("arriving");
        }
      });
      if (grew) continue;
      record.removedNodes.forEach((node) => {
        const row = node as HTMLElement;
        if (row.nodeType !== 1 || !row.classList?.contains("nrow") || row.classList.contains("leaving") || ghosts.has(row) || added.has(row)) return;
        fold(row, list, record.nextSibling);
      });
    }
  };

  // What comes into a list: rows that were added to a list that is shown drop in (or rise), a list that comes whole has its first rows enter.
  const entered = new WeakSet<HTMLElement>();
  const all = (root: HTMLElement, selector: string): HTMLElement[] => [
    ...(root.matches(selector) ? [root] : []),
    ...Array.from(root.querySelectorAll<HTMLElement>(selector)),
  ];
  const arrived = (node: Node): void => {
    const root = node as HTMLElement;
    if (root.nodeType !== 1 || typeof root.matches !== "function" || ghosts.has(root)) return;
    for (const row of all(root, ROWS)) {
      const tile = tileOf(row);
      if (tile) watch(tile);
    }
    // While a page comes, its rows enter by themselves (page-motion.ts).
    if (!doc.documentElement?.dataset?.motion) {
      for (const list of all(root, LISTS)) {
        Array.from(list.children).forEach((row, index) => {
          const one = row as HTMLElement;
          if (entered.has(one) || one.classList.contains("arriving") || one.classList.contains("leaving")) return;
          entered.add(one);
          enter(one, index);
        });
      }
    }
    for (const row of all(root, ARRIVING)) {
      if (entered.has(row) || !row.parentElement?.matches(LISTS)) continue;
      entered.add(row);
      const key = keyOf(row);
      dropRow(row, key ? takeDrop(key) : null);
    }
  };
  // The tiles of the rows that went from the page are let go of as they go. A tile that rests leaned out (the pointer is over its row, and the
  // tail of its last touch is over) asks for no frame, and the frame is what finds that a tile is no longer in the page (`paint`). Where its
  // row is taken away with no pointerout (that is told of a row that stays, not of one that goes), the page kept the tile, and the row that
  // it holds, until the next touch. A row that only moved is in the page again by the time that this is told, and keeps its tile.
  const gone = (node: Node): void => {
    const root = node as HTMLElement;
    if (root.nodeType !== 1 || typeof root.matches !== "function" || ghosts.has(root)) return;
    for (const row of all(root, ROWS)) {
      const tile = tileOf(row);
      if (tile && !tile.isConnected) hide(tile);
    }
  };
  // A project that begins to miss tools while its row is shown shakes, as one that is first seen does.
  const flagged = (record: MutationRecord): void => {
    const row = record.target as HTMLElement;
    if (record.oldValue !== null || !row.hasAttribute?.("data-missing")) return;
    const tile = tileOf(row);
    if (tile && visible.has(tile)) {
      shook.add(tile);
      shake(tile, 0);
    }
  };
  const mutations =
    typeof view?.MutationObserver === "function"
      ? new view.MutationObserver((records) => {
          changes(records);
          for (const record of records) {
            if (record.type === "attributes") flagged(record);
            else {
              record.removedNodes.forEach(gone);
              record.addedNodes.forEach(arrived);
            }
          }
        })
      : null;
  const start = (): void => {
    if (!doc.body) return;
    arrived(doc.body);
    mutations?.observe(doc.body, { childList: true, subtree: true, attributes: true, attributeFilter: ["data-missing"], attributeOldValue: true });
  };
  if (doc.readyState === "loading") listen(doc, "DOMContentLoaded", start);
  else start();

  return {
    life,
    uninstall: () => {
      for (const stop of stops.splice(0)) stop();
      mutations?.disconnect();
      watcher?.disconnect();
      for (const [ghost, timer] of folding) {
        clearTimeout(timer);
        ghost.remove();
      }
      folding.clear();
      life.stop();
    },
  };
}

// The page installs it as it starts: what the projects do is the page's own. A test has no page.
if (typeof document !== "undefined" && typeof window !== "undefined" && typeof document.addEventListener === "function") installProjects(document);
