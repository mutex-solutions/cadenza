// A highlighted @name can be read in every look: WCAG AA, 4.5 to 1, with the colours the stylesheets really give.
import { STYLES, SCHEMES } from "@cadenza/tokens";
import { contrast, mix } from "@cadenza/tokens/color";
import { expect, it } from "vitest";
import tokens from "../../../theme/tokens.gen.css?inline";
import mentions from "./mentions.css?inline";

type Look = Record<"style" | "scheme" | "mode", string>;

const rules = [...tokens.matchAll(/(:root[^{}]*)\{([^{}]*)\}/g)].map(([, on = "", says = ""]) => ({ on: on.split(","), says }));

/** The variables of a look, as the cascade gives them: the more a selector asks, the later it counts. */
function variables(look: Look): Record<string, string> {
  const hits = rules.flatMap(({ on, says }) => {
    const asks = on
      .map((selector) => [...selector.matchAll(/\[data-(\w+)="?(\w+)"?\]/g)])
      .filter((all) => all.every(([, name = "", value]) => look[name as keyof Look] === value));
    return asks.length ? [{ says, weight: Math.max(...asks.map((all) => all.length)) }] : [];
  });
  hits.sort((a, b) => a.weight - b.weight);
  return Object.fromEntries(
    hits.flatMap(({ says }) => [...says.matchAll(/--([\w-]+):([^;]+);/g)].map(([, name, value]) => [name, value?.trim()])),
  );
}

/** A colour as #RRGGBB: a variable, or a mix of two. */
function colour(vars: Record<string, string>, value = ""): string {
  const mixed = /^color-mix\(in srgb, ?(var\(--\w+\)) (\d+)%, ?(var\(--\w+\))\)$/.exec(value);
  if (mixed) return mix(colour(vars, mixed[1]), Number(mixed[2]) / 100, colour(vars, mixed[3]));
  const name = /^var\(--(\w+)\)$/.exec(value)?.[1];
  return name ? colour(vars, vars[name]) : value;
}

const looks: Look[] = STYLES.flatMap(({ id: style }) =>
  SCHEMES.flatMap(({ id: scheme }) => ["light", "dark"].map((mode) => ({ style, scheme, mode }))),
);

it("an @name reaches 4.5 to 1 on its tint in all 120 looks", () => {
  const rule = /button\.cz-mention\s*\{([^}]*)\}/.exec(mentions)?.[1] ?? "";
  const says = (property: string) => new RegExp(`(?:^|[;\\s])${property}:\\s*([^;]+);`).exec(rule)?.[1];
  const pale = looks.flatMap((look) => {
    const vars = variables(look);
    const ratio = contrast(colour(vars, says("color")), colour(vars, says("background")));
    return ratio < 4.5 ? [`${look.style}/${look.scheme}/${look.mode} ${ratio.toFixed(2)}`] : [];
  });
  expect(looks).toHaveLength(120);
  expect(pale).toEqual([]);
});
