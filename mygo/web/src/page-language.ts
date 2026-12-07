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

// The language that the person chose for the pages of the browser: the pages of the gateway and this interface, which the
// gateway serves. The gateway keeps the choice in a cookie of the browser (mygo/gateway/language.go), which it reads for its
// own pages; the interface reads the same cookie as it starts and writes it when the person chooses here, so that the two
// are in one language, whichever of them the choice was made on. Without a choice both follow the browser: the gateway its
// Accept-Language, and the interface navigator.language, which the browser takes from the same list.

import type { Lang } from "./i18n";

/** The cookie of the gateway that keeps the choice, "en" or "zh". */
export const languageCookie = "vfox-plus-gateway-language";

// Where the interface kept its choice before the cookie was the place of it: read once, into the cookie, and removed.
const formerKey = "vfox-plus-lang";

// How long the choice is kept, as the gateway keeps it: a year, in seconds.
const life = 365 * 24 * 60 * 60;

const isLang = (value: string | null | undefined): value is Lang => value === "en" || value === "zh";

/** The language that the person chose for the pages, or "system" where they chose none. */
export function chosenLanguage(): Lang | "system" {
  const former = takeFormerChoice();
  const kept = cookieValue(languageCookie);
  if (isLang(kept)) return kept;
  if (isLang(former)) {
    rememberLanguage(former);
    return former;
  }
  return "system";
}

/** Keeps the choice of the person where the gateway reads it: "en" or "zh", and "system" forgets it. */
export function rememberLanguage(mode: string): void {
  const attributes = "; Path=/; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
  try {
    document.cookie = isLang(mode) ? `${languageCookie}=${mode}; Max-Age=${life}${attributes}` : `${languageCookie}=; Max-Age=0${attributes}`;
  } catch {
    /* a page without cookies */
  }
}

// The choice that the interface kept in the storage of the browser, which goes from there.
function takeFormerChoice(): string | null {
  try {
    const former = localStorage.getItem(formerKey);
    if (former !== null) localStorage.removeItem(formerKey);
    return former;
  } catch {
    /* private mode */
    return null;
  }
}

// The value of the cookie of the name that the browser sends with the page, if there is one.
function cookieValue(name: string): string | undefined {
  try {
    for (const pair of document.cookie.split(";")) {
      const [key, ...value] = pair.trim().split("=");
      if (key === name) return value.join("=");
    }
  } catch {
    /* a page without cookies */
  }
  return undefined;
}
