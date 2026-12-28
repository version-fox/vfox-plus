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

// The picture of the work that the computer runs, as the page draws it (pictures.ts): the element that draws it is given the family of
// the task that it shows and the parcels of that family, and the stages of an installation in words come under it for an installation,
// the one kind of task that has stages, and for no other (docs/en/dev/design-system.md#the-pictures-of-the-functions). The desktop
// application and the phone app hold the same of their pictures (mygo/ui/pictures_family_test.go, the tests of the phone's overview).

import { afterEach, describe, expect, it, vi } from "vitest";
import { bound, drawn } from "./fake-page";
import type { Family, Pictured } from "./family";
import { setLang } from "./i18n";
import { activityCard } from "./pictures";
import type { Parcel, Pipeline } from "./scene";

// The pictures are elements of the page, which a test has none of.
vi.mock("./activity", () => ({}));
vi.mock("./atlas", () => ({}));

afterEach(() => setLang("en"));

/** The status of a task, as the parcel says it. */
type TaskStatus = Parcel["status"];

/** The operation that a task of each family runs, by the name that the task gives it: an installation has none. */
const OPERATIONS: Record<Family, string | undefined> = {
  install: undefined,
  use: "use",
  plugins: "updatePlugin",
  migrate: "migrate",
  uninstall: "uninstall",
};
const FAMILIES = Object.keys(OPERATIONS) as Family[];
const OTHERS = FAMILIES.filter((family) => family !== "install");
const STATUSES: TaskStatus[] = ["running", "queued", "succeeded", "failed", "cancelled"];

const parcelOf = (family: Family, status: TaskStatus, over: Partial<Parcel> = {}): Parcel => ({
  task: 7,
  environment: "local",
  sdk: "go",
  version: "1.24",
  status,
  ...(OPERATIONS[family] === undefined ? {} : { operation: OPERATIONS[family] }),
  ...over,
});

/** The parcels of a family as the pipeline of its picture holds them: where the one that ran is, by the way that it stands. */
function pipelineOf(parcel: Parcel): Pipeline {
  if (parcel.status === "running") return { current: parcel, queue: [], ended: [] };
  if (parcel.status === "queued") return { queue: [parcel], ended: [] };
  return { queue: [], ended: [parcel] };
}

const cardOf = (family: Family, parcel: Parcel) => {
  const pipeline = pipelineOf(parcel);
  return { pipeline, card: activityCard({ family, pipeline }) };
};

const STAGES = 'id="conveyorSteps"';

describe("the picture of the overview", () => {
  it("is given the family of the task that it shows and the parcels of that family, which the element reads", () => {
    for (const family of FAMILIES) {
      const { pipeline, card } = cardOf(family, parcelOf(family, "running"));
      expect(bound(card, 'id="activity"', ".family="), family).toBe(family);
      // The very pipeline, so that the picture is not woken by a copy of what it has seen.
      expect(bound(card, 'id="activity"', ".pipeline="), family).toBe(pipeline);
      expect(bound(card, 'id="activity"', ".language="), family).toBe("en");
    }
  });

  it("is given the language that the page speaks", () => {
    setLang("zh");
    const { card } = cardOf("use", parcelOf("use", "running"));
    expect(bound(card, 'id="activity"', ".language=")).toBe("zh");
  });

  it("opens the tasks, whichever the picture is", () => {
    for (const family of FAMILIES) {
      const { card } = cardOf(family, parcelOf(family, "running"));
      expect(typeof bound(card, 'id="activity"', "@vfox-open="), family).toBe("function");
    }
  });
});

describe("the stages of an installation in words", () => {
  it("come under the conveyor, with the stage that it is at and how far the download is", () => {
    const { card } = cardOf("install", parcelOf("install", "running", { stage: "download", progress: 0.42 }));
    const markup = drawn(card);
    expect(markup).toContain(STAGES);
    // The stage that it is at is the one that the row marks as current, and it says how far the download is.
    expect(markup).toMatch(/step current aria-current=step>[^]*?<span>Download 42%<\/span>/);
    expect(markup.match(/aria-current=step>/g)).toHaveLength(1);
  });

  it("come under the conveyor for the installation that ended last, where none runs", () => {
    for (const status of ["succeeded", "failed", "cancelled"] as const) {
      const { card } = cardOf("install", parcelOf("install", status, { stage: "download" }));
      expect(drawn(card), status).toContain(STAGES);
    }
  });

  it("are none for installations that only wait, which the conveyor says by their number", () => {
    const { card } = cardOf("install", parcelOf("install", "queued"));
    expect(drawn(card)).not.toContain(STAGES);
  });

  it("are none under the picture of any other function, whatever its task is doing", () => {
    for (const family of OTHERS) {
      for (const status of STATUSES) {
        const markup = drawn(cardOf(family, parcelOf(family, status, { stage: "download", progress: 0.42 })).card);
        expect(markup, `${family} ${status}`).not.toContain(STAGES);
        expect(markup, `${family} ${status}`).not.toContain('class="step ');
      }
    }
  });

  it("follow the family that the picture has, and not the kind of the parcel that it was given", () => {
    const parcel = parcelOf("install", "running", { stage: "download" });
    const other: Pictured = { family: "use", pipeline: pipelineOf(parcel) };
    expect(drawn(activityCard(other))).not.toContain(STAGES);
    expect(drawn(activityCard({ family: "install", pipeline: pipelineOf(parcel) }))).toContain(STAGES);
  });
});
