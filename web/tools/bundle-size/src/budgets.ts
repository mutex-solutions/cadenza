// The budgets (web/size-budgets.json, CONTRIBUTING.md "Bundle size") and the
// check of one measurement against them.
import { KB, type Baseline } from "./baseline.ts";
import { APP_PAGE, type FileSize, type Measurement } from "./measure.ts";

/** web/size-budgets.json. Sizes are KB (1024 bytes) of Brotli unless the name says otherwise. */
export interface Budgets {
  web: {
    initialJsKB: number;
    initialCssKB: number;
    laterChunkKB: number;
    publicPageJsKB: number;
    publicPages: string[];
    preloadedFonts: number;
    preloadedFontWoff2KB: number;
  };
  phone: { hermesBundleMB: number; apkMB: number };
  growthKB: number;
}

/** Something a budget applies to: a total or one file, in bytes. */
export interface Subject {
  key: string;
  size: number;
  limit: number;
}

/** The outcome of checking budgets. */
export interface BudgetResult {
  subjects: Subject[];
  /** Over budget and not allowed by the baseline. */
  failures: string[];
  /** Over budget, within what the baseline allows. */
  known: { key: string; size: number; allowed: number }[];
  /** Baseline lines that can be lowered or dropped. */
  stale: string[];
}

const sum = (files: FileSize[], keys: string[]) => keys.reduce((n, k) => n + (files.find((f) => f.key === k)?.brotli ?? 0), 0);

/** Everything a budget applies to, in this measurement. */
export function subjects(m: Measurement, b: Budgets): Subject[] {
  const app = m.pages[APP_PAGE] ?? { scripts: [], styles: [], fonts: [] };
  const out: Subject[] = [
    { key: "total:initial-js", size: sum(m.files, app.scripts), limit: b.web.initialJsKB * KB },
    { key: "total:initial-css", size: sum(m.files, app.styles), limit: b.web.initialCssKB * KB },
  ];
  for (const page of b.web.publicPages) {
    const load = m.pages[page];
    if (load) out.push({ key: `total:public-js:${page}`, size: sum(m.files, load.scripts), limit: b.web.publicPageJsKB * KB });
  }
  for (const f of m.files) {
    if (f.group === "chunk" || f.group === "viewer") out.push({ key: f.key, size: f.brotli, limit: b.web.laterChunkKB * KB });
  }
  for (const key of app.fonts) {
    const font = m.files.find((f) => f.key === key);
    if (font) out.push({ key: `font:${key}`, size: font.raw, limit: b.web.preloadedFontWoff2KB * KB });
  }
  return out;
}

/** Rules that are not sizes: how many fonts are preloaded, and in which format. */
function fontRules(m: Measurement, b: Budgets): string[] {
  const fonts = m.pages[APP_PAGE]?.fonts ?? [];
  const out: string[] = [];
  if (fonts.length > b.web.preloadedFonts) {
    out.push(`${fonts.length} fonts are preloaded; the budget is ${b.web.preloadedFonts}. Load the rest on use.`);
  }
  for (const f of fonts.filter((f) => !f.endsWith(".woff2"))) out.push(`preloaded font ${f} is not WOFF2.`);
  return out;
}

const kb = (n: number) => `${(n / KB).toFixed(1)} KB`;

/** Checks a measurement against the budgets, letting baseline entries stay over up to their size. */
export function checkBudgets(m: Measurement, b: Budgets, baseline: Baseline): BudgetResult {
  const all = subjects(m, b);
  const result: BudgetResult = { subjects: all, failures: fontRules(m, b), known: [], stale: [] };
  for (const s of all) {
    const allowedKB = baseline.get(s.key);
    if (s.size <= s.limit) {
      if (allowedKB !== undefined) result.stale.push(`${s.key} is within budget now: drop its line`);
      continue;
    }
    if (allowedKB === undefined) {
      result.failures.push(`${s.key} is ${kb(s.size)}, over its ${kb(s.limit)} budget.`);
    } else if (s.size > allowedKB * KB) {
      result.failures.push(`${s.key} is ${kb(s.size)}: over its ${kb(s.limit)} budget and above the ${allowedKB} KB the baseline allows.`);
    } else {
      result.known.push({ key: s.key, size: s.size, allowed: allowedKB * KB });
      if (Math.ceil(s.size / KB) < allowedKB) result.stale.push(`${s.key} shrank: lower its line to ${Math.ceil(s.size / KB)}`);
    }
  }
  const present = new Set(all.map((s) => s.key));
  for (const key of baseline.keys()) if (!present.has(key)) result.stale.push(`${key} no longer exists: drop its line`);
  return result;
}

/** The subjects over budget, for writing a new baseline. */
export function overBudget(result: BudgetResult): Subject[] {
  return result.subjects.filter((s) => s.size > s.limit);
}
