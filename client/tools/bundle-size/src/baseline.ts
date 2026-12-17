// The bundle baseline (client/size-baseline.txt): what was already over budget
// when the check arrived, one "<key> <KB>" line each. It may only shrink:
// `cadenza-check baselines` fails a PR that adds or raises a line.

/** Allowed size per budget key, in whole KB (1024 bytes). */
export type Baseline = Map<string, number>;

export const KB = 1024;

const HEADER = `# Over budget before the bundle check existed (client/size-budgets.json).
# One "<key> <KB>" line each: that key may stay over budget up to that size,
# never more. This file only shrinks: lower or drop a line when you make a
# file smaller (pnpm size:baseline). Never add one.
`;

/** Reads a baseline; blank lines and "#" comments are skipped. */
export function parseBaseline(text: string): Baseline {
  const out: Baseline = new Map();
  text.split("\n").forEach((raw, i) => {
    const line = raw.trim();
    if (!line || line.startsWith("#")) return;
    const fields = line.split(/\s+/);
    const kb = Number(fields[1]);
    if (fields.length !== 2 || !Number.isInteger(kb) || kb <= 0) {
      throw new Error(`size baseline line ${i + 1}: want "<key> <KB>", got ${JSON.stringify(raw)}`);
    }
    out.set(fields[0] ?? "", kb);
  });
  return out;
}

/** Writes a baseline allowing each over-budget key its current size, rounded up to a KB. */
export function formatBaseline(over: { key: string; size: number }[]): string {
  const lines = [...over].sort((a, b) => a.key.localeCompare(b.key)).map((o) => `${o.key} ${Math.ceil(o.size / KB)}`);
  return HEADER + lines.join("\n") + (lines.length ? "\n" : "");
}
