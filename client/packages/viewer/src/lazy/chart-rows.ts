/** How many rows a chart may make itself, beyond those it brings: a few words of a spec can ask for any number. */
import * as vega from "vega";

/**
 * In one run of the chart. The server says the same number when a chart is posted (internal/template/chart.go).
 * @internal Exported for its tests.
 */
export const MAX_MADE_ROWS = 100_000;

type Row = Record<string, unknown>;
type Read = (row: Row) => unknown;
type Flow = { stamp(): number };
type Pulse = { dataflow: Flow; SOURCE: number; add?: Row[]; source?: Row[]; pulses?: Pulse[]; materialize(of: number): Pulse };
/** What a transform is given, by the names in Vega's documentation. */
type Given = Record<"start" | "stop" | "step" | "steps" | "minsteps" | "maxsteps" | "count", number> & {
  cross?: boolean;
  groupby?: Read[];
  fields: Read[];
  key: Read;
  keyvals?: unknown[];
  probs?: unknown[];
  precision?: number;
} & Partial<Record<"extent" | "extentMinor" | "extentMajor" | "step" | "stepMinor" | "stepMajor", unknown>>;

const runs = new WeakMap<Flow, { stamp: number; rows: number }>();
const stopped = new WeakSet<object>();

/** Whether this chart was stopped, and so isn't drawn whole. */
export const madeTooMany = (view: object): boolean => stopped.has(view);

function count(flow: Flow, rows: number): void {
  const stamp = flow.stamp();
  let run = runs.get(flow);
  if (run?.stamp !== stamp) runs.set(flow, (run = { stamp, rows: 0 }));
  if (rows > 0) run.rows += rows;
  if (run.rows > MAX_MADE_ROWS) {
    stopped.add(flow);
    throw new Error("the chart makes too many rows");
  }
}

// Vega reads "9" as a number too, and so does the arithmetic here.
const steps = (start: number, stop: number, step: number) => Math.ceil((stop - start) / step);
/** How many groups the rows are in: one when there are none, which Vega samples too. */
const kinds = (rows: Row[], by: Read[] = []) => new Set(rows.map((row) => String(by.map((read) => read(row))))).size || 1;
const samples = (_: Given) => Math.max(_.steps || _.minsteps || 25, _.steps || _.maxsteps || 200) + 1;
/** The few an axis or a legend usually has are no rows of the chart. */
const ticks = (_: Given) => (_.count > 100 ? +_.count : 0);

const sizes = (...given: unknown[]): number[] => (given.flat(2) as number[]).filter((n) => n != null).map(Math.abs);
/** About how many points a map's grid has: it is one row, and a small step fills the memory. */
function gridPoints(_: Given): number {
  const wide = 2 * Math.max(180, ...sizes(_.extent, _.extentMinor, _.extentMajor));
  return (wide / Math.min(10, ...sizes(_.step, _.stepMinor, _.stepMajor))) * (wide / 2 / Math.abs(_.precision ?? 2.5) + 5);
}

/** The most rows each of Vega's transforms makes of the rows it reads. */
const makes: Record<string, (_: Given, rows: Row[]) => number> = {
  sequence: (_) => steps(_.start, _.stop, _.step || 1),
  density: samples,
  kde: (_, rows) => samples(_) * kinds(rows, _.groupby),
  quantile: (_, rows) => (_.probs?.length ?? steps(0, 1, _.step || 0.01)) * kinds(rows, _.groupby),
  cross: (_, rows) => rows.length ** 2,
  aggregate: (_, rows) => (_.cross && _.groupby ? _.groupby.reduce((all, read) => all * kinds(rows, [read]), 1) : 0),
  fold: (_, rows) => rows.length * _.fields.length,
  flatten: (_, rows) =>
    rows.reduce((all, row) => all + Math.max(...(_.fields as ((row: Row) => unknown[])[]).map((read) => read(row).length)), 0),
  impute: (_, rows) => {
    const named = (_.keyvals ?? []).map(String);
    const known = new Set(named);
    return (
      (named.length +
        kinds(
          rows.filter((row) => !known.has(String(_.key(row)))),
          [_.key],
        )) *
      kinds(rows, _.groupby)
    );
  },
  graticule: gridPoints,
  axisticks: ticks,
  legendentries: ticks,
};

/** The rows a transform reads. A scale over several parts of a chart gets them as one pulse that only holds the others. */
const rowsOf = (pulse: Pulse): Row[] => pulse.pulses?.flatMap(rowsOf) ?? pulse.materialize(pulse.SOURCE).source ?? pulse.add ?? [];

for (const [name, most] of Object.entries(makes)) {
  const made = (vega.transforms as unknown as Record<string, { prototype: { transform(_: Given, pulse: Pulse): unknown } }>)[name]
    ?.prototype;
  if (!made) continue;
  const { transform } = made;
  made.transform = function (_, pulse) {
    count(pulse.dataflow, most(_, rowsOf(pulse)));
    return transform.call(this, _, pulse);
  };
}

const sequence = vega.expressionFunction("sequence") as (...args: number[]) => unknown;
vega.expressionFunction("sequence", function (this: { context: { dataflow: Flow } }, ...args: number[]) {
  const [start = 0, stop = 0, step = 1] = args.length < 2 ? [0, ...args] : args;
  count(this.context.dataflow, steps(start, stop, step));
  return sequence(...args);
});
