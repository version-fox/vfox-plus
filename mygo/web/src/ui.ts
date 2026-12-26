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

// The shared pieces of the pages, as templates of lit-html: icons and avatars,
// progress, states, chips and headers.

import { html, nothing } from "lit-html";
import { ifDefined } from "lit-html/directives/if-defined.js";
import type { Section } from "./api";
import { countedText } from "./count-text";
import { avatarClass, initial, projectInitials, tileClass, txt } from "./dom";
import { formatCount, t, tf } from "./i18n";
import { onTurn } from "./settings-motion";

/**
 * The name of a control for assistive technology: what it does, and what it does it to, where a row of it is one of many, with a space between
 * (`Remove from group Alpha`), as the desktop names the buttons of its rows (`tooltip + " " + name`, mygo/ui/groups.go), so that what the
 * scenarios of the desktop press by name is what the web interface's has by name.
 */
export function named(action: string, name: string): string {
  return tf("namedAction", { action, name });
}

export function icon(name: string, cls = "") {
  // The chevron of a control that opens a menu turns over while its menu is open, on the fast spatial spring (theme.css).
  const look = name === "keyboard-arrow-down" ? "ic chev" : "ic";
  return html`<svg class=${cls ? look + " " + cls : look} aria-hidden="true"><use href=${"#i-" + name}></use></svg>`;
}

/** The avatar of a plugin. */
export function avatar(name: string, large = false) {
  const letters = initial(name);
  const look = avatarClass(name) + (large ? " lg" : "") + (letters.length > 1 ? " two" : "");
  return html`<span class=${look} aria-hidden="true"><span>${letters}</span></span>`;
}

/** The tile of a project: a folder on a square of the colour of its name. */
export function projectTile(name: string, large = false) {
  return html`<span class=${tileClass(name) + (large ? " lg" : "")} aria-hidden="true">${projectInitials(name)}</span>`;
}

/**
 * The large tile at the head of the page of a project. It is alive as the tiles of the rows are (project-motion.ts), but by itself, as the desktop's
 * tile that is in no row is (pages.Tile): it is awake for its entrance, and as the pointer comes onto it or moves over it, it leans out while the
 * pointer is over it, and it rests with no frame asked for once the tail of its last touch is over. It has no row to be pressed or to be touched by
 * the keyboard, and where its project misses tools it does not shake: the page says that in words.
 */
export function headTile(name: string) {
  return html`<span class=${tileClass(name) + " lg"} data-living aria-hidden="true">${projectInitials(name)}</span>`;
}

function wave() {
  return html`<svg width="120" height="8" viewBox="0 0 120 8" preserveAspectRatio="none" aria-hidden="true">
    <path d="M0 4 Q 10 0 20 4 T 40 4 T 60 4 T 80 4 T 100 4 T 120 4" fill="none" stroke="currentColor" stroke-width="3.2" stroke-linecap="round"></path>
  </svg>`;
}

/** The wavy progress bar: how far something is, from 0 to 1, or that it goes on (null). */
export function wavy(progress: number | null, label: string) {
  if (progress == null) {
    return html`<div class="wavy ind" role="progressbar" aria-label=${label}><div class="fill">${wave()}</div></div>`;
  }
  const p = Math.max(0, Math.min(1, progress));
  return html`<div class="wavy" role="progressbar" aria-label=${label} aria-valuemin="0" aria-valuemax="100" aria-valuenow=${Math.round(p * 100)}>
    <div class="fill" style=${"width:" + p * 100 + "%"}>${wave()}</div>
    ${p > 0.02 && p < 0.999 ? html`<span class="stop"></span>` : nothing}
  </div>`;
}

export function spinner(label = t("loading"), small = false) {
  return html`<div class=${small ? "loader sm" : "loader"} role="progressbar" aria-label=${label}><div class="blob"></div></div>`;
}

export interface State {
  /** An error, which colours the shape. */
  error?: boolean;
  icon: string;
  title: string;
  body?: unknown;
  /** What follows the text across the width of the state, such as a command to copy. */
  extra?: unknown;
  /**
   * The buttons, under the text: one, or a list of them, each of which comes in on a turn of its own. Each is one element, which the box
   * that holds it is as large as; one that is not there (nothing, undefined) is none, and takes no turn.
   */
  actions?: unknown;
}

/** The actions that a state was given as a list, one that is given alone being a list of one. */
const actionsGiven = (actions: unknown): unknown[] => (Array.isArray(actions) ? actions : actions ? [actions] : []);

/** Whether an action is there to be drawn: `nothing`, and what a template draws as nothing, is none. */
const actionThere = (action: unknown): boolean => Boolean(action) && action !== nothing;

/**
 * An empty or failed state: an icon on a large shape, what it is, and what to do. Its parts come in one after the other as it is drawn
 * (the icon, the title, the text, what follows it, and then each of the buttons: each rises into its place STAGGER_STEP after the part
 * before it, as the items of every other group do, once for the nodes that are new), and a part that is not there takes no turn. A
 * message with a text and three buttons has its parts on the turns 0 (the icon), 1 (the title), 2 (the text) and 3, 4 and 5 (the buttons);
 * one with no text and four buttons on 0, 1 and 2, 3, 4, 5, as the desktop's (mygo/ui/kit/parts.go: StatusMessage) has them. The turns from
 * STAGGER_MAX on are in their places from the start (motion.ts: enter).
 *
 * Each button is held in a box of its own, which is what rises. The box is as large as the button and is laid out in the row of them as the
 * button would be (theme.css: .stateaction holds it as a flex container, which it fills), and it is no element that assistive technology or the
 * keyboard knows of: the buttons keep their order and their names. The web's `enter` fades as well as rises, which the desktop's does not.
 */
export function stateBlock(state: State) {
  let turn = 0;
  const next = () => onTurn(turn++);
  const given = actionsGiven(state.actions);
  return html`<div class=${state.error ? "state err" : "state"}>
    <div class="shape" ${next()}>${icon(state.icon)}</div>
    <h2 ${next()}>${state.title}</h2>
    ${state.body ? html`<div class="t-body" ${next()}>${state.body}</div>` : nothing}
    ${state.extra ? html`<div class="stateextra" ${next()}>${state.extra}</div>` : nothing}
    ${given.length ? html`<div class="stateactions">${given.filter(actionThere).map((action) => html`<div class="stateaction" ${next()}>${action}</div>`)}</div>` : nothing}
  </div>`;
}

/** What a section of the inventory shows in place of its list while it loads or failed, null once it has its list. */
export function sectionStatus<T>(section: Section<T> | undefined, retry: () => void) {
  if (!section) return spinner();
  const empty = !section.value || !section.value.length;
  if (section.loading && empty) return spinner();
  if (section.error && empty) {
    return stateBlock({
      error: true,
      icon: "error",
      title: t("failed"),
      body: section.error,
      actions: html`<button type="button" class="btn" @click=${retry}>${t("refresh")}</button>`,
    });
  }
  return null;
}

export interface Chip {
  label: string;
  /** How many the chip leaves, said after its label. */
  count?: number;
  pressed: boolean;
  onClick: () => void;
  /** Values that the tools which drive the page find a chip by. */
  value?: string;
  name?: string;
  data?: string;
}

/** A filter chip. */
export function chip(c: Chip) {
  return html`<button type="button" class="chip" aria-pressed=${c.pressed} data-v=${ifDefined(c.value)} data-name=${ifDefined(c.name)}
    data-value=${ifDefined(c.data)} @click=${c.onClick}><span class="ck">${icon("check", "sm")}</span><span>${c.label}</span>${c.count === undefined
      ? nothing
      : html` <span class="chipcount">${countedText(formatCount(c.count), c.count)}</span>`}</button>`;
}

/** A small label that warns, such as of a version that changed since vfox installed it. */
export function warningTag(label: string) {
  return html`<span class="tag warn">${icon("warning", "sm")}${label}</span>`;
}

/** A small label, filled when it marks the version that is in use. */
export function tag(label: string, current = false) {
  return html`<span class=${current ? "tag cur" : "tag"}>${label}</span>`;
}

/** The line of a version name that a profile takes apart: its source and its flavors. */
export function partsLine(parts: { source?: { name: { en: string; zh: string } }; flavors?: string[] } | undefined, lang: string): string {
  if (!parts) return "";
  const names: string[] = [];
  if (parts.source) names.push(txt(parts.source.name, lang));
  names.push(...(parts.flavors || []));
  return names.filter(Boolean).join(" · ");
}

export interface PageHeader {
  title: string;
  subtitle?: string;
  /** The page above this one: the header has a back button. */
  back?: () => void;
  backId?: string;
  actions?: unknown;
}

/** The header of a page: a back button below the first page of a destination, the title, and the actions. */
export function pageHeader(h: PageHeader) {
  return html`<header class=${h.back ? "pagehead sub" : "pagehead"}>
    ${h.back
      ? html`<button type="button" class="iconbtn back" id=${ifDefined(h.backId)} aria-label=${t("back")} title=${t("back")} @click=${h.back}>${icon("arrow-back")}</button>`
      : nothing}
    <div class="headtext">
      <h1 class="pagetitle">${h.title}</h1>
      ${h.subtitle ? html`<div class="muted t-body subtitle">${h.subtitle}</div>` : nothing}
    </div>
    ${h.actions ? html`<div class="headactions">${h.actions}</div>` : nothing}
  </header>`;
}

/** The title of a section of a page, with the action of the section at its end, as SectionHeader of the desktop. */
export function sectionHeader(title: string, action?: unknown, id?: string) {
  return html`<div class="grouphead"><h2 class="sectiontitle" id=${ifDefined(id)}>${title}</h2>${action ?? nothing}</div>`;
}

/**
 * The title of a group of a page, with the action of the group at its end. The title is a text, or a text that says a count that
 * rolls where it changes (`countedText`), which names the heading whole for assistive technology.
 */
export function groupHeader(title: unknown, action?: unknown, id?: string) {
  return html`<div class="grouphead"><h2 class="sectionlabel" id=${ifDefined(id)}>${title}</h2>${action ?? nothing}</div>`;
}
