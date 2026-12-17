// Command line for the bundle budgets (CONTRIBUTING.md "Bundle size"):
//
//   cli.ts compress <dir>                 write .br and .gz next to the build's text files
//   cli.ts prune <dir>                    delete files that have a .gz copy (the server's embedded copy only)
//   cli.ts measure <dist> <out.json>      measure a build
//   cli.ts check [--dist d | --head f] [--base f] [--report f]
//                                         budgets, and growth against main's measurement;
//                                         the PR description comes from $PR_BODY
//   cli.ts baseline [--dist d]            rewrite client/size-baseline.txt from a build
//   cli.ts phone --bundle n --apk n       the phone app's budgets, in bytes
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { formatBaseline, parseBaseline } from "./baseline.ts";
import { checkBudgets, overBudget, type Budgets } from "./budgets.ts";
import { compareFiles, growthFailures, growthReason } from "./compare.ts";
import { compressDir, pruneDir } from "./compress.ts";
import { APP_PAGE, measureDist, type Measurement } from "./measure.ts";
import { checkPhone } from "./phone.ts";
import { markdown } from "./report.ts";

const WEB = fileURLToPath(new URL("../../../", import.meta.url));

/** Where the inputs are; tests point them elsewhere. */
export interface Paths {
  budgets: string;
  baseline: string;
  dist: string;
}

export const DEFAULT_PATHS: Paths = {
  budgets: `${WEB}size-budgets.json`,
  baseline: `${WEB}size-baseline.txt`,
  dist: `${WEB}apps/web/dist`,
};

const readJSON = <T>(path: string): T => JSON.parse(readFileSync(path, "utf8")) as T;
const loadBaseline = (path: string) => parseBaseline(existsSync(path) ? readFileSync(path, "utf8") : "");

function measure(paths: Paths, dist: string): Promise<Measurement> {
  const budgets = readJSON<Budgets>(paths.budgets);
  return measureDist(dist, [APP_PAGE, ...budgets.web.publicPages]);
}

/** Options of the check command. */
export interface CheckOptions {
  dist?: string;
  head?: string;
  base?: string;
  report?: string;
  prBody: string;
}

/** Checks budgets and growth, writes the report, and returns the failures. */
export async function check(paths: Paths, o: CheckOptions): Promise<string[]> {
  const budgets = readJSON<Budgets>(paths.budgets);
  const head = o.head ? readJSON<Measurement>(o.head) : await measure(paths, o.dist ?? paths.dist);
  const result = checkBudgets(head, budgets, loadBaseline(paths.baseline));
  const rows = o.base ? compareFiles(readJSON<Measurement>(o.base), head) : [];
  const failures = [...result.failures, ...growthFailures(rows, budgets.growthKB, o.prBody)];
  const report = markdown({ head, rows, budgets: result, failures, reason: growthReason(o.prBody) });
  if (o.report) writeFileSync(o.report, report);
  else console.log(report);
  return failures;
}

/** The phone command: checks the Android build's sizes, given in bytes. */
function phone(paths: Paths, values: { bundle?: string; apk?: string }): number {
  const sizes = { bundle: Number(values.bundle), apk: Number(values.apk) };
  if (!(sizes.bundle > 0 && sizes.apk > 0)) {
    console.error("phone: give --bundle and --apk as sizes in bytes");
    return 2;
  }
  const r = checkPhone(sizes, readJSON<Budgets>(paths.budgets));
  for (const l of r.lines) console.log(l);
  for (const f of r.failures) console.error(`FAIL ${f}`);
  return r.failures.length ? 1 : 0;
}

/** Runs a command and returns the exit code. */
export async function run(argv: string[], paths: Paths = DEFAULT_PATHS, env = process.env): Promise<number> {
  const [command, ...rest] = argv;
  const { values, positionals } = parseArgs({
    args: rest,
    allowPositionals: true,
    options: {
      dist: { type: "string" },
      head: { type: "string" },
      base: { type: "string" },
      report: { type: "string" },
      bundle: { type: "string" },
      apk: { type: "string" },
    },
  });
  switch (command) {
    case "compress": {
      const n = (await compressDir(positionals[0] ?? paths.dist)).length;
      console.log(`compressed ${n} files (.br and .gz)`);
      return 0;
    }
    case "prune":
      if (!positionals[0]) {
        console.error("prune: name the folder (the server's copy of the build, never the measured one)");
        return 2;
      }
      console.log(`pruned ${pruneDir(positionals[0]).length} files that have a .gz copy`);
      return 0;
    case "measure":
      writeFileSync(positionals[1] ?? "size.json", JSON.stringify(await measure(paths, positionals[0] ?? paths.dist), null, 1));
      return 0;
    case "check": {
      const failures = await check(paths, { ...values, prBody: env.PR_BODY ?? "" });
      for (const f of failures) console.error(`FAIL ${f}`);
      return failures.length ? 1 : 0;
    }
    case "baseline": {
      const head = await measure(paths, values.dist ?? paths.dist);
      const over = overBudget(checkBudgets(head, readJSON<Budgets>(paths.budgets), new Map()));
      writeFileSync(paths.baseline, formatBaseline(over));
      console.log(`${paths.baseline}: ${over.length} entries`);
      return 0;
    }
    case "phone":
      return phone(paths, values);
    default:
      console.error("usage: cli.ts compress|measure|check|baseline|phone (see the comment at the top of cli.ts)");
      return 2;
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) process.exitCode = await run(process.argv.slice(2));
