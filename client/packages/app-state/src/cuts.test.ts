// Where the apps shorten a text, it ends after a whole character as people see it.
import { expect, it } from "vitest";
import { unsavedWords } from "./artifact/saveUnsaved.ts";
import { spotOnPart } from "./artifact/spots.ts";
import { versionTabs } from "./artifact/versions.ts";
import { clipSearch } from "./library/filters.ts";
import { initials } from "./names/initials.ts";
import { keptTitle } from "./recent/recent.ts";
import { pairFromLink } from "./settings/machines.ts";

const FAMILY = "👨\u200d👩\u200d👧\u200d👦";
const FLAG = "🇻🇳";

it("never cuts inside an emoji, a flag or an accented letter", () => {
  for (const one of [FAMILY, FLAG, "x\u0301"]) {
    const many = one.repeat(400);
    /** Nothing but whole ones, with … after them or not. */
    const whole = (text: string) => expect(text.replace("…", "").replaceAll(one, "")).toBe("");
    whole(unsavedWords.choose(many).split(/[“”]/)[1] ?? "?");
    whole(spotOnPart({ attachment: 0, quote: many }).slice(1, -1));
    whole(clipSearch(many));
    whole(keptTitle(many));
    whole(pairFromLink(`?name=${encodeURIComponent(many)}`).name);
    whole(versionTabs([{ id: "p", title: many, attachments: [] }])[0]?.label.replace("Version 1 · ", "") ?? "?");
  }
});

it("takes a whole flag for a badge", () => {
  expect(initials(`${FLAG} An`)).toBe(`${FLAG}A`);
  expect(initials(`An ${FAMILY}${FAMILY}`)).toBe(`A${FAMILY}`);
});
