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

// <vfox-activity>: the picture of the work that the computer runs as tasks, which the family of the task that it shows chooses
// (`family`, family.ts): a conveyor, which turns when it is dragged, for the installations, and an orbit, a loom, locks or a
// rhythm for the other functions. The work of another family is another picture, which starts anew and rises into the place of the
// old one (picture-rise.ts). A press opens the tasks (it says so with the event vfox-open). The picture is awake on touch
// (awake.ts, docs/en/dev/design-system.md#awake-on-touch): it moves as it is shown, while the pointer is over it or the keyboard
// touches it, while something runs and for a tail after the last of that, and at rest it asks for no frame at all.

import { drawActivity } from "./activity-draw";
import { activityFrame, followed, moves, newMemory, remember } from "./activity-model";
import type { ActivityTexts } from "./activity-paint";
import { parseMode, type ActivityMode } from "./activity-view";
import type { Size } from "./camera";
import { Awake, browserHost, ENTRANCE_ARRIVAL, ENTRANCE_BURST, followWindow, touches, WEB_TAIL, type Touch } from "./awake";
import { conveyorFrame, restart, YAW_RANGE } from "./conveyor-model";
import { modeOf, pictureSays, type Family } from "./family";
import { t, tf, type Lang } from "./i18n";
import type { Painter } from "./paint";
import { Picture } from "./picture";
import { riseInto } from "./picture-rise";
import { shownParcel, type Pipeline } from "./scene";

function texts(): ActivityTexts {
  return {
    stages: [t("conveyorResolve"), t("conveyorDownload"), t("conveyorVerify"), t("conveyorUnpack"), t("conveyorInstalled")],
    failed: t("conveyorFailed"),
    cancelled: t("statusCancelled"),
    shelf: t("conveyorShelf"),
    percent: (percent) => tf("conveyorPercent", { percent }),
    queued: (count) => tf("conveyorQueued", { count }),
    status: { queued: t("statusQueued"), running: t("statusRunning"), done: t("statusDone"), failed: t("statusFailed"), cancelled: t("statusCancelled") },
  };
}

export class ActivityPicture extends Picture {
  private shown: Pipeline = { queue: [], ended: [] };
  private chosen: ActivityMode = "conveyor";
  /** The family of the work that the picture shows; the installations, where a page says none. */
  private pictured: Family | "" = "install";
  /** Whether a mode was given before: the picture that a page is made with is in its place, and one that takes another's place rises. */
  private placed = false;
  private memory = newMemory();
  private spoken: Lang | null = null;
  /** The clock of the picture, which gives it its energy and its phase and says whether it asks for another frame. */
  // What the pictures of the modes do as they appear (the parcels that come in, the notes that fall on, the stars that come out) goes by
  // their age and takes the longest entrance there is; what they do after a touch (the light that the pointer cast, the ring that a
  // press sent out) settles by itself, which takes the tail of the clock: only what touches one in its first frames is the window
  // arriving, and any touch after that has the tail follow.
  private readonly wake = new Awake({ tail: WEB_TAIL, entrance: ENTRANCE_BURST, arrival: ENTRANCE_ARRIVAL });
  private readonly host = browserHost(() => this.still);
  private untouch: (() => void)[] = [];

  constructor() {
    super({ yaw: YAW_RANGE, low: 0, high: 0 });
  }

  /** Touches the picture for a moment: the keyboard, the wheel, a change of state. */
  poke(kind: Touch): void {
    this.touch(() => this.wake.poke(kind, performance.now()));
  }

  /** Begins a touch that lasts, such as the pointer over the picture, or ends it. */
  hold(kind: Touch, on: boolean): void {
    this.touch(() => this.wake.hold(kind, on, performance.now()));
  }

  // The picture is drawn again where the touch woke it from rest: its frame asks for those that follow.
  private touch(change: () => void): void {
    const rested = !this.wake.awake(performance.now());
    change();
    if (rested) this.invalidate();
  }

  /**
   * The family of the work that the picture shows, which chooses the picture (family.ts). The work of another family is another
   * picture, which starts anew, with nothing that it remembers, and rises into its place.
   */
  set family(family: Family | "") {
    this.pictured = family;
    this.mode = modeOf(family);
    this.describe();
  }

  /** The picture that is drawn, which the family chooses (and which tests may choose); another one starts anew. */
  set mode(mode: ActivityMode) {
    const chosen = parseMode(mode);
    // The style of a mode, such as the cursor of one that turns, goes by the attribute.
    this.setAttribute("mode", chosen);
    const came = this.placed;
    this.placed = true;
    if (chosen === this.chosen) return;
    this.chosen = chosen;
    this.reset();
    this.invalidate();
    // The picture that the page is made with is in place from the first frame; one that takes the place of another comes in on its own.
    if (came) riseInto(this);
  }

  /**
   * The parcels of the family that the picture shows (scene.Pipeline.Of). The picture is drawn again for any, and its clock is
   * touched where the parcel that it shows changed (a task that ended, a stage that was reached, a line that vfox said), as the
   * desktop's is (activity.go, `remember`): the ending is drawn within the tail that follows. The page reads the scene again for the
   * events of the computer that are no task's (a version set, a project added), which says the same of the tasks: that touches nothing.
   */
  set pipeline(pipeline: Pipeline) {
    if (pipeline === this.shown) return;
    const changed = followed(shownParcel(this.shown)) !== followed(shownParcel(pipeline));
    this.shown = pipeline;
    this.describe();
    if (changed) this.poke("state");
    this.invalidate();
  }

  /** The language that the picture speaks. */
  set language(language: Lang) {
    if (language === this.spoken) return;
    this.spoken = language;
    this.describe();
    this.invalidate();
  }

  override connectedCallback(): void {
    this.setAttribute("role", "button");
    if (!this.hasAttribute("mode")) this.setAttribute("mode", this.chosen);
    this.tabIndex = 0;
    this.describe();
    super.connectedCallback();
    // What touches the picture touches its clock, and a page that is hidden or a window that lost the focus pauses it.
    this.untouch = [touches(this, this), followWindow(this.wake, this.host, () => this.invalidate())];
  }

  override disconnectedCallback(): void {
    for (const stop of this.untouch) stop();
    this.untouch = [];
    super.disconnectedCallback();
  }

  protected override reset(): void {
    super.reset();
    this.memory = newMemory();
    // A picture that is shown again, or in another mode, starts anew: with its entrance.
    this.wake.restart();
  }

  protected draw(painter: Painter, now: number, size: Size): boolean {
    const parcel = shownParcel(this.shown);
    if (remember(this.memory, parcel, now)) restart(this.motions, now);
    // An installation that runs holds the picture awake, at full energy, until it ends; the tail begins then.
    this.wake.hold("state", parcel?.status === "running", now);
    const options = { text: this.textSize, still: this.still, pulse: this.wake.advance(now, this.still) };
    const turns = this.chosen === "conveyor";
    const frame = turns
      ? conveyorFrame(this.shown, this.memory, this.motions, now, { ...options, yaw: this.view(now).yaw })
      : activityFrame(this.chosen, this.shown, this.memory, this.motions, now, options);
    drawActivity(painter, frame, size, texts());
    this.style.cursor = turns && this.turn.dragging ? "grabbing" : "";
    return moves(frame);
  }

  protected activate(): void {
    this.dispatchEvent(new CustomEvent("vfox-open"));
  }

  private describe(): void {
    this.setAttribute("aria-label", pictureSays({ family: this.pictured, pipeline: this.shown }));
  }
}

customElements.define("vfox-activity", ActivityPicture);
