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

// The newest release of vfox+ and what it says of itself, in the About group of the settings (GET /api/update; the desktop's
// mygo/ui/update.go shows the same). The notes are the words of someone else: they are shown as text, line by line, with only a
// heading and a bullet told apart, and never as markup.

import { html, nothing } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import { api, ApiError, type Release } from "./api";
import { t, tf } from "./i18n";
import { openSheet } from "./overlay";
import { update } from "./render";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { onTurn } from "./settings-motion";
import { icon } from "./ui";

interface ReleaseState {
  /** What the computer said of the newest release; null until it says, or where it could not. */
  release: Release | null;
  loading: boolean;
  /** Whether the computer has no such answer (an older vfox+) or could not look: the row is left out. */
  missing: boolean;
}

export const releaseState: ReleaseState = { release: null, loading: false, missing: false };

/** Asks the computer for the newest release, once at a time. */
export async function loadRelease(): Promise<void> {
  if (releaseState.loading) return;
  releaseState.loading = true;
  try {
    const release = (await api("/api/update")) as Release;
    // A computer that could not look for the newest release answers with no version: the row stays away.
    releaseState.release = release.version ? release : null;
    releaseState.missing = !release.version;
  } catch (error) {
    if (!(error instanceof ApiError) || error.status === 404 || error.status === 502 || error.status === 504) releaseState.missing = true;
  } finally {
    releaseState.loading = false;
  }
  update();
}

/** A line of the notes, told by its mark: a heading (`#`), a bullet (`-`, `*`, `+`) or text; the mark is not shown. */
export interface NoteLine {
  kind: "heading" | "bullet" | "text" | "gap";
  text: string;
}

/** Reads the lines of the notes as plain text: what is told apart is the mark of a line, and nothing of it becomes markup. */
export function noteLines(lines: string[]): NoteLine[] {
  return lines.map((line) => {
    if (line.trim() === "") return { kind: "gap", text: "" };
    const heading = /^\s{0,3}#{1,6}\s+(.*)$/.exec(line);
    if (heading) return { kind: "heading", text: heading[1].replace(/\s+#+\s*$/, "") };
    const bullet = /^\s*[-*+]\s+(.*)$/.exec(line);
    if (bullet) return { kind: "bullet", text: bullet[1] };
    return { kind: "text", text: line };
  });
}

/** What the About group says of the version: the current one, and whether a newer is out. */
export function releaseSummary(release: Release): string {
  return release.newer ? tf("updateAvailable", { version: release.version }) : t("updateUpToDate");
}

/** The address that the link of the release page takes: only a web address of the computer's answer. */
const pageOf = (release: Release): string => (/^https:\/\//.test(release.page ?? "") ? release.page! : "");

/** The notes of the release, in a sheet. */
export function openNotes(release: Release): void {
  // The lines come in one after another as the sheet opens, the first eight (settings-motion.ts), as they do on the desktop: the
  // gaps between paragraphs take no turn, and the line that says that there is more is in its place from the start.
  let turns = 0;
  const lines = noteLines(release.notes ?? []).map((line, at) => ({ line, at, turn: line.kind === "gap" ? -1 : turns++ }));
  const page = pageOf(release);
  openSheet({
    title: () => tf("updateNotesTitle", { version: release.version }),
    icon: "update",
    body: (close) => html`<div class="notes" id="releaseNotes">
        ${repeat(
          lines,
          (one) => one.at,
          ({ line, turn }) =>
            line.kind === "gap"
              ? html`<span class="notegap"></span>`
              : line.kind === "heading"
                ? html`<b class="noteline" ${onTurn(turn)}>${line.text}</b>`
                : line.kind === "bullet"
                  ? html`<span class="noteline bullet" ${onTurn(turn)}>${line.text}</span>`
                  : html`<span class="noteline" ${onTurn(turn)}>${line.text}</span>`,
        )}
        ${release.truncated ? html`<span class="muted t-body">${t("updateNotesMore")}</span>` : nothing}
      </div>
      <div class="actions">
        ${page ? html`<a class="btn text" id="releasePage" href=${page} target="_blank" rel="noopener noreferrer">${icon("open-in-new", "sm")}<span>${t("updateOpenReleases")}</span></a>` : nothing}
        <button type="button" class="btn text" data-autofocus @click=${close}>${t("close")}</button>
      </div>`,
  });
}

// The row that the About group has once the computer has answered, which grows in as the answer comes, after the page was shown
// (rows.ts); the page that is shown with the answer has it in place.
const releaseRows = new RowMemory<Release>(rowClock);

/**
 * The row of the About group for the version: it opens the notes of the newest release. Nothing where the computer has none, and
 * where it comes after the group was shown it grows in.
 */
export function releaseRow() {
  const release = releaseState.release;
  return foldingList(releaseRows, release ? [release] : [], () => "release", (held) => html`<button type="button" class="item setting" id="aboutRelease" @click=${() => openNotes(held)}>
    <span class="icon-tile">${icon("update")}</span>
    <span class="grow"><b>${held.current ? tf("updateCurrent", { version: held.current }) : tf("updateNotesTitle", { version: held.version })}</b><span class="muted t-body">${releaseSummary(held)}</span></span>
    ${icon("chevron-right", "muted")}
  </button>`);
}
