/** What a diagram says to people who hear the page: its name, its kind and its connections as a list, which nobody sees. */
import { h } from "../dom.ts";
import type { Ctx } from "../types.ts";
import { arr, obj, str, type Obj } from "./values.ts";

const MAX_LINES = 50;
/** A state inside a state inside a state: mermaid's own nesting is no deeper in a diagram that can be read. */
const MAX_DEPTH = 20;

/** What mermaid calls a kind, and what a person does. */
const KINDS: Record<string, string> = {
  flowchart: "flowchart",
  "flowchart-v2": "flowchart",
  sequence: "sequence diagram",
  class: "class diagram",
  classDiagram: "class diagram",
  state: "state diagram",
  stateDiagram: "state diagram",
  er: "entity relationship diagram",
  gantt: "Gantt chart",
  pie: "pie chart",
  mindmap: "mind map",
  timeline: "timeline",
  journey: "user journey",
  gitGraph: "Git graph",
};

/** The author's words as text: a label can hold tags and escapes, and nothing of a parsed page like this one loads or runs. */
function plainText(value: unknown): string {
  const source = str(value)
    .replaceAll("\u2060", "") // diagramSource.ts
    .replace(/ﬂ°°(\d+)¶ß/g, "&#$1;") // how mermaid keeps #9829; and #quot; while it reads
    .replace(/ﬂ°(\w+)¶ß/g, "&$1;")
    .replace(/<br\s*\/?>/gi, " ");
  const text = /[<&]/.test(source) ? (new DOMParser().parseFromString(source, "text/html").body.textContent ?? "") : source;
  return text.replace(/\s+/g, " ").trim();
}

/** Calls what a kind of diagram has under this name; a map gives its values. */
function read(db: Obj, name: string): Obj[] {
  const f = db[name];
  const all: unknown = typeof f === "function" ? f.call(db) : [];
  return (all instanceof Map ? [...(all.values() as Iterable<unknown>)] : arr(all)).map(obj);
}

/** Remember whole labels as they go into the list, before adding words like “to”. */
function narration(title: string) {
  const labels = new Set([title, ""]);
  const say = (text: string) => {
    labels.add(text);
    return text;
  };
  const line = (what: string, words: unknown) => [what, say(plainText(words))].filter(Boolean).join(": ");
  const lone = (names: Map<string, string>, connected: Set<string>) =>
    [...names].flatMap(([id, name]) => (connected.has(id) || !name ? [] : [`${say(name)}, not connected`]));
  return { labels, say, line, lone };
}
type Narration = ReturnType<typeof narration>;

function flow(db: Obj, { say, line, lone }: Narration): string[] {
  const groups = read(db, "getSubGraphs");
  const names = new Map(
    read(db, "getVertices").map((v) => {
      const name = plainText(v.text) || str(v.id);
      return [str(v.id), v.labelType === "markdown" ? name.replaceAll("*", "") : name];
    }),
  );
  for (const g of groups) names.set(str(g.id), plainText(g.title) || str(g.id));
  const name = (id: unknown) => say(names.get(str(id)) ?? str(id));
  const seen = new Set(groups.map((g) => str(g.id)));
  const lines: string[] = [];
  for (const e of read(db, "getEdges")) {
    // An invisible one only moves things apart.
    if (e.stroke === "invisible") continue;
    seen.add(str(e.start)).add(str(e.end));
    const type = str(e.type);
    const [a, b] = [name(e.start), name(e.end)];
    const how = type === "arrow_open" ? `${a} and ${b}` : `${a} to ${b}${type.startsWith("double_") ? " and back" : ""}`;
    lines.push(line(how, e.text));
  }
  const inside = groups.map((g) => line(`Inside ${name(g.id)}`, arr(g.nodes).map(name).join(", ")));
  return [...lines, ...inside, ...lone(names, seen)];
}

/** The parts of a sequence that hold messages, by how mermaid numbers them (its LINETYPE). */
const PARTS: Record<number, string> = {
  10: "loop",
  12: "alt",
  13: "else",
  15: "opt",
  19: "par",
  20: "and",
  27: "critical",
  28: "option",
  30: "break",
  32: "par",
};
const ENDS: Record<number, string> = { 11: "loop", 14: "alt", 16: "opt", 21: "par", 29: "critical", 31: "break" };
const NOTE = 2;
const BOTH_WAYS = [33, 34];

function sequence(db: Obj, { say, line, lone }: Narration): string[] {
  const names = new Map(read(db, "getActors").map((a) => [str(a.name), plainText(a.description) || str(a.name)]));
  const name = (id: unknown) => say(names.get(str(id)) ?? str(id));
  const seen = new Set<string>();
  const lines = read(db, "getMessages").flatMap((m) => {
    const type = Number(m.type);
    const part = PARTS[type];
    if (part) {
      const message = plainText(m.message);
      return [message ? `${say(part)} ${say(`[${message}]`)}` : say(part)];
    }
    if (ENDS[type]) return [`end of ${ENDS[type]}`];
    // What is left without both ends only draws a bar, a colour or the numbers.
    if (!m.from || !m.to) return [];
    const [a, b] = [name(m.from), name(m.to)];
    if (type === NOTE) return [line(`Note on ${a === b ? a : `${a} and ${b}`}`, m.message)];
    seen.add(str(m.from)).add(str(m.to));
    return [line(`${a} to ${b}${BOTH_WAYS.includes(type) ? " and back" : ""}`, m.message)];
  });
  const boxes = read(db, "getBoxes").flatMap((b) =>
    b.name ? [line(`Inside ${say(plainText(b.name))}`, arr(b.actorKeys).map(name).join(", "))] : [],
  );
  return [...lines, ...boxes, ...lone(names, seen)];
}

function states(db: Obj, { say, line, lone }: Narration): string[] {
  const names = new Map<string, string>();
  const seen = new Set<string>();
  const lines: string[] = [];
  const holders = new Set(["root"]);
  const learn = (s: Obj) => {
    const id = str(s.id);
    const said = plainText(arr(s.descriptions).map(str).join(" ") || s.description);
    if (said || !names.has(id)) names.set(id, said || id);
    if (s.doc) holders.add(id);
  };
  const stateName = (id: string) => {
    // Mermaid's own names for the two ends of a diagram, or of a state that holds others.
    const end = /^(.*)_(start|end)\d*$/.exec(id);
    if (end?.[1] !== undefined && holders.has(end[1])) return end[2] === "start" ? "Start" : "End";
    return names.get(id) ?? id;
  };
  const name = (id: string) => say(stateName(id));
  const connect = (a: string, b: string, words: unknown, where: string) => {
    seen.add(a).add(b);
    lines.push(line(`${where}${name(a)} to ${name(b)}`, words));
  };
  /** First every name, then the lines: a state can be named after it was connected. */
  const learnInside = (doc: unknown, depth = 0) => {
    if (depth > MAX_DEPTH) return;
    for (const stmt of arr(doc).map(obj)) {
      if (stmt.stmt === "state") learn(stmt);
      for (const side of [stmt.state1, stmt.state2]) if (side) learn(obj(side));
      learnInside(stmt.doc, depth + 1);
    }
  };
  const all = read(db, "getStates");
  for (const s of all) {
    learn(s);
    learnInside(s.doc);
  }
  for (const r of read(db, "getRelations")) connect(str(r.id1), str(r.id2), r.relationTitle, "");
  const inside = (s: Obj, depth: number) => {
    const note = obj(s.note);
    if (note.text) lines.push(line(`Note on ${name(str(s.id))}`, note.text));
    if (!s.doc || depth > MAX_DEPTH) return;
    seen.add(str(s.id));
    for (const stmt of arr(s.doc).map(obj)) {
      if (stmt.stmt === "relation")
        connect(str(obj(stmt.state1).id), str(obj(stmt.state2).id), stmt.description, `Inside ${name(str(s.id))}, `);
      if (stmt.stmt === "state") inside(stmt, depth + 1);
    }
  };
  for (const s of all) inside(s, 0);
  return [...lines, ...lone(new Map([...names.keys()].map((id) => [id, stateName(id)])), seen)];
}

/** Mermaid's numbers for the ends of a line between classes: a diamond, a triangle, a filled diamond. The rest are arrows. */
const PART_OF = [0, 2];
const EXTENDS = 1;

function classes(db: Obj, { say, line, lone }: Narration): string[] {
  const all = read(db, "getClasses");
  const names = new Map(all.map((c) => [str(c.id), plainText(c.label) || str(c.id)]));
  const name = (id: unknown) => say(names.get(str(id)) ?? str(id));
  const seen = new Set<string>();
  const lines = read(db, "getRelations").map((r) => {
    seen.add(str(r.id1)).add(str(r.id2));
    const { type1, type2 } = obj(r.relation);
    const count = (title: unknown) => (title && title !== "none" ? ` (${say(plainText(title))})` : "");
    let [a, b] = [name(r.id1) + count(r.relationTitle1), name(r.id2) + count(r.relationTitle2)];
    const single = type1 === "none" || type2 === "none";
    const at = type2 === "none" ? type1 : type2;
    // The sign stands at the class the other one extends, or is part of.
    if (type2 === "none") [a, b] = [b, a];
    let how = "to";
    if (at === "none") how = "and";
    else if (single && at === EXTENDS) how = "extends";
    else if (single && PART_OF.includes(Number(at))) how = "is part of";
    return line(`${a} ${how} ${b}${single ? "" : " and back"}`, r.title);
  });
  const held = all.flatMap((c) => {
    const members = [...arr(c.members), ...arr(c.methods)].map((m) => {
      const { getDisplayDetails } = obj(m);
      return typeof getDisplayDetails === "function" ? say(plainText(obj(getDisplayDetails.call(m)).displayText)) : "";
    });
    const has = [...arr(c.annotations).map((a) => say(`«${plainText(a)}»`)), ...members].filter(Boolean);
    return has.length ? [`${name(c.id)} has ${has.join(", ")}`] : [];
  });
  const notes = read(db, "getNotes").map((n) => line(n.class ? `Note on ${name(n.class)}` : "Note", n.text));
  return [...lines, ...held, ...notes, ...lone(names, seen)];
}

function entities(db: Obj, { say, line, lone }: Narration): string[] {
  const all = read(db, "getEntities");
  const names = new Map(all.map((e) => [str(e.id), plainText(e.alias) || plainText(e.label)]));
  const name = (id: unknown) => say(names.get(str(id)) ?? str(id));
  const seen = new Set<string>();
  const lines = read(db, "getRelationships").map((r) => {
    seen.add(str(r.entityA)).add(str(r.entityB));
    return line(`${name(r.entityA)} to ${name(r.entityB)}`, r.roleA);
  });
  const held = all.flatMap((e) => {
    const fields = arr(e.attributes)
      .map(obj)
      .map((a) => [a.type, a.name, arr(a.keys).map(str).join(", "), a.comment].map(plainText).map(say).filter(Boolean).join(" "));
    return fields.length ? [`${name(e.id)} has ${fields.join("; ")}`] : [];
  });
  return [...lines, ...held, ...lone(names, seen)];
}

const READERS: Record<string, (db: Obj, narration: Narration) => string[]> = {
  flowchart: flow,
  "sequence diagram": sequence,
  "state diagram": states,
  "class diagram": classes,
  "entity relationship diagram": entities,
};

/** Nothing when this kind has no connections, or mermaid gives them in a form that isn't known here. */
function linesOf(kind: string, db: unknown, words: Narration): string[] {
  try {
    return db ? (READERS[kind]?.(obj(db), words) ?? []) : [];
  } catch {
    return [];
  }
}

/** textContent alone joins the words on either side of a line break. */
function drawnLabel(el: Element): string {
  if (el.querySelector("br")) {
    el = el.cloneNode(true) as Element;
    for (const br of el.querySelectorAll("br")) br.replaceWith(" ");
  }
  return (el.textContent ?? "")
    .replace(/[\u200b\u2060]/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

/** Whether the list has every word of the picture, and the picture nothing to press: only then it has nothing to add. */
function saysAll(svg: Element, labels: Set<string>): boolean {
  const pressed = ["href", "xlink:href", "tabindex"];
  if ([...svg.querySelectorAll("a,[tabindex]")].some((el) => pressed.some((name) => el.hasAttribute(name)))) return false;
  // The numbers of a sequence are the order of the list.
  return [...svg.querySelectorAll("text:not(.sequenceNumber),foreignObject")].every((el) => labels.has(drawnLabel(el)));
}

export interface DiagramWords {
  words: HTMLElement;
  /** Fills in what the finished diagram says, each time it is drawn; `db` is what mermaid read in its source. */
  tell(drawn: ParentNode, db: unknown): void;
}

/** The words of a diagram: until it is drawn, only its name. */
export function diagramWords(ctx: Ctx, label: string): DiagramWords {
  const d = ctx.doc;
  const words = h(d, "div", { class: "cz-chart-words cz-visually-hidden" });
  const nameLine = (title: string, kind: string) =>
    // A block without a name of its own is called "Diagram" already.
    h(d, "p", { text: title }, title.toLowerCase() !== kind && h(d, "span", { text: title ? `, ${kind}` : kind, attrs: { lang: "en" } }));
  words.append(nameLine(label, "diagram"));
  const tell = (drawn: ParentNode, db: unknown) => {
    const svg = drawn.querySelector("svg");
    if (!svg) return;
    const kind = KINDS[svg.getAttribute("aria-roledescription") ?? ""] ?? "diagram";
    const own = svg.querySelector("title")?.textContent || svg.querySelector("[class$=TitleText]")?.textContent;
    const title = plainText(own) || label;
    const spoken = narration(title);
    const lines = linesOf(kind, db, spoken);
    const first = lines.slice(0, MAX_LINES);
    const about = plainText(svg.querySelector("desc")?.textContent);
    words.replaceChildren(
      nameLine(title, lines.length > MAX_LINES ? `${kind}, first ${MAX_LINES} of ${lines.length} lines` : kind),
      ...(about ? [h(d, "p", { text: about })] : []),
      lines.length
        ? h(d, "ul", {}, ...first.map((text) => h(d, "li", { text })))
        : h(d, "p", { text: "Its connections can't be listed. Only the words in the picture can be read out.", attrs: { lang: "en" } }),
    );
    if (first.length && first.length === lines.length && saysAll(svg, spoken.labels)) svg.setAttribute("aria-hidden", "true");
    else if (!svg.hasAttribute("aria-labelledby")) svg.setAttribute("aria-label", title ? `${title}, ${kind}` : kind);
  };
  return { words, tell };
}
