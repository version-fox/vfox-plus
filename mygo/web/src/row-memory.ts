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

// What a list that is drawn again remembers of the rows that it drew, so that a row that goes does not just vanish
// (docs/en/dev/ui-spec.md#notices, "Marking"): it stays where it was, folding its height away on a spatial spring while the rows
// below follow it up, and is gone once that is over; and a row that comes after the list was shown grows in the same way. The
// style sheet moves them (.nrow); this keeps which row is leaving and which has arrived, and for how long a row that leaves stays.

/** A row of a list as it is drawn now. */
export interface Drawn<T> {
  key: string;
  value: T;
  /** Whether the row is on its way out: the list does not have it any more, and what it drew of it is kept until its fold is over. */
  leaving: boolean;
  /** Whether the row came after the list was shown, and grows in. It stays so while the row is there: its animation is the class's. */
  arriving: boolean;
}

/** What a memory needs of the page, which a test gives its own. */
export interface Clock {
  /** Whether motion is off (a person who asks for less of it): rows then change in place. */
  still: () => boolean;
  /** How long a row takes to fold away, in milliseconds: the default spatial spring. */
  fold: () => number;
  /** Runs `run` after that many milliseconds. */
  after: (run: () => void, milliseconds: number) => void;
  /** Says that the list is to be drawn again, as a row that left is gone. */
  changed: () => void;
}

// Every list that remembers its rows, which the page makes forget them as another page is shown.
const lists = new Set<{ forget(): void }>();

/** Has every list forget what it drew, as the page changes or shows another environment: what it holds then is no arrival, and no row leaves. */
export function forgetRows(): void {
  for (const list of lists) list.forget();
}

/** The rows of one list, as they were drawn last. */
export class RowMemory<T> {
  // Null before the first drawing: what the list holds then is no arrival.
  private shown: Drawn<T>[] | null = null;
  // The rows that are leaving, with the number of the leaving that a timer ends: a row that came back and left again is not taken
  // away by the timer of the first.
  private leaving = new Map<string, number>();
  private count = 0;

  constructor(private readonly clock: Clock) {
    lists.add(this);
  }

  /**
   * The rows to draw now, from the rows that the list holds, in their order: the rows that were drawn and are not held any more stay
   * where they were, leaving, and those that were not drawn before and are held now are arriving. The first drawing, and any
   * while motion is off, has no row that leaves or arrives.
   */
  draw(rows: { key: string; value: T }[]): Drawn<T>[] {
    const before = this.shown;
    if (before === null || this.clock.still()) {
      this.leaving.clear();
      this.shown = rows.map((row) => ({ ...row, leaving: false, arriving: false }));
      return this.shown;
    }
    const drawnBefore = new Map(before.map((row) => [row.key, row]));
    const result: Drawn<T>[] = rows.map((row) => ({ ...row, leaving: false, arriving: !drawnBefore.has(row.key) || drawnBefore.get(row.key)!.arriving }));
    const held = new Set(rows.map((row) => row.key));
    for (const key of this.leaving.keys()) if (held.has(key)) this.leaving.delete(key);
    // A row that is not held any more stays after the row that came before it and is still there, or first where none did. The rows
    // that stay behind a row are gathered under its key as the rows that were drawn are gone through, and put in when the rows that
    // are drawn now are, so that the order is made in one pass: a search for the place of each row that stays, in a list that has the
    // rows put in already, takes a time that grows with the square of the rows.
    const stay = new Map<string | null, Drawn<T>[]>();
    let after: string | null = null;
    for (const row of before) {
      if (held.has(row.key)) {
        after = row.key;
        continue;
      }
      const gone: Drawn<T> = { key: row.key, value: row.value, leaving: true, arriving: false };
      const trail = stay.get(after);
      if (trail) trail.push(gone);
      else stay.set(after, [gone]);
      if (!this.leaving.has(row.key)) this.leave(row.key);
    }
    const ordered = stay.get(null) ?? [];
    for (const row of result) {
      ordered.push(row);
      // Taken out, so that a key that the list holds twice has the rows that stay after its first row only.
      const trail = stay.get(row.key);
      if (trail) {
        ordered.push(...trail);
        stay.delete(row.key);
      }
    }
    this.shown = ordered;
    return ordered;
  }

  /**
   * Whether the last drawing has a row, one that is leaving included: what holds the rows (a list that is left out where it is empty)
   * stays for as long as the last row folds away.
   */
  get drawing(): boolean {
    return (this.shown?.length ?? 0) > 0;
  }

  /** Whether the last drawing has the row with the key, one that is leaving included: what a row that leaves draws, it draws until it is gone. */
  holds(key: string): boolean {
    return this.shown?.some((row) => row.key === key) ?? false;
  }

  // Starts the end of a row: once its fold is over it is not kept any more.
  private leave(key: string): void {
    const episode = ++this.count;
    this.leaving.set(key, episode);
    this.clock.after(() => {
      if (this.leaving.get(key) !== episode || this.shown === null) return;
      this.leaving.delete(key);
      this.shown = this.shown.filter((row) => !(row.key === key && row.leaving));
      this.clock.changed();
    }, this.clock.fold());
  }

  /** Forgets what was drawn, as the list is not shown any more: the next drawing is a first one. */
  forget(): void {
    this.shown = null;
    this.leaving.clear();
  }
}
