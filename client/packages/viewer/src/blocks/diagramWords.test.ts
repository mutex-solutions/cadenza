import mermaid from "mermaid";
import { beforeAll, expect, it, vi } from "vitest";
import { renderAttachment, setLazyLoaders } from "../core.ts";
import { slotAttachment } from "../test/fixtures.ts";
import { ctx, FakeIO, flush, installIO, options } from "../test/setup.ts";
import { diagramWords } from "./diagramWords.ts";

beforeAll(() => mermaid.initialize({ startOnLoad: false, securityLevel: "strict" }));

const lines = (el: ParentNode) => [...el.querySelectorAll("li")].map((li) => li.textContent);

/** What the words say of a source, with a picture that shows `drawn`. */
async function told(source: string, drawn: string[] = [], inside = "") {
  const { type, db } = await mermaid.mermaidAPI.getDiagramFromText(source);
  const { words, tell } = diagramWords(ctx(), "Flow");
  const box = document.createElement("div");
  box.innerHTML = `<svg aria-roledescription="${type}">${inside}</svg>`;
  const svg = box.querySelector("svg")!;
  for (const text of drawn) svg.append(Object.assign(document.createElementNS(svg.namespaceURI, "text"), { textContent: text }));
  tell(box, db);
  return { words, svg, lines: lines(words), text: [...words.querySelectorAll("p")].map((p) => p.textContent) };
}

it("says a flowchart's connections with the names of its boxes, then its groups and what stands alone", async () => {
  const { lines, text, svg } = await told(
    "graph TD\n A[Start] -->|yes| B[End]\n B <--> Web\n A --- B\n A ~~~ B\n C[Alone]\n subgraph Web\n D\n end",
    ["Start", "End", "yes", "Web", "Alone", "D"],
  );
  expect(text).toEqual(["Flow, flowchart"]);
  expect(lines).toEqual([
    "Start to End: yes",
    "End to Web and back",
    "Start and End",
    "Inside Web: D",
    "Alone, not connected",
    "D, not connected",
  ]);
  expect(svg.getAttribute("aria-hidden")).toBe("true");
});

it("says a sequence in its order, with its notes and parts", async () => {
  const { lines, svg } = await told(
    "sequenceDiagram\n autonumber\n participant A as Alice\n participant C\n A->>B: hi\n loop every day\n B-->>A: ok\n end\n Note over A,B: late\n B<<->>A: both",
    ["Alice", "B", "C", "hi", "loop", "[every day]", "ok", "late", "both"],
    '<text class="sequenceNumber">1</text>',
  );
  expect(lines).toEqual([
    "Alice to B: hi",
    "loop [every day]",
    "B to Alice: ok",
    "end of loop",
    "Note on Alice and B: late",
    "B to Alice and back: both",
    "C, not connected",
  ]);
  expect(svg.getAttribute("aria-hidden")).toBe("true");
});

it("says the states, also those inside another, and tells an end from a state called so", async () => {
  const { lines } = await told(
    "stateDiagram-v2\n [*] --> job_start\n job_start --> big: go\n job_start: Job starts\n state big {\n [*] --> a\n a --> b: next\n }\n note right of big: slow\n big --> [*]",
  );
  expect(lines).toEqual([
    "Start to Job starts",
    "Job starts to big: go",
    "big to End",
    "Note on big: slow",
    "Inside big, Start to a",
    "Inside big, a to b: next",
  ]);
});

it("says how classes and tables belong together, and what they hold", async () => {
  const classes = await told('classDiagram\n Http <|-- Https : is\n Http: +get()\n A *-- C\n A "1" --> "*" B\n note for Http "old"');
  expect(classes.lines).toEqual(["Https extends Http: is", "C is part of A", "A (1) to B (*)", "Http has +get()", "Note on Http: old"]);
  const tables = await told("erDiagram\n CUSTOMER ||--o{ ORDER : places\n ORDER { int id PK }\n LONE");
  expect(tables.text).toEqual(["Flow, entity relationship diagram"]);
  expect(tables.lines).toEqual(["CUSTOMER to ORDER: places", "ORDER has int id PK", "LONE, not connected"]);
});

it("says plainly that a kind without connections has none to list, and leaves the picture's words", async () => {
  const { lines, text, svg } = await told('pie title Pets\n "Dogs" : 3', ["Dogs"]);
  expect(lines).toEqual([]);
  expect(text).toEqual(["Flow, pie chart", "Its connections can't be listed. Only the words in the picture can be read out."]);
  expect(svg.hasAttribute("aria-hidden")).toBe(false);
  expect(svg.getAttribute("aria-label")).toBe("Flow, pie chart");
});

it("keeps the picture for everybody when it shows a word or a link that the list doesn't have", async () => {
  expect((await told("graph TD\n A-->B", ["A", "B", "a caption"])).svg.hasAttribute("aria-hidden")).toBe(false);
  expect((await told("graph TD\n A-->B", ["A", "B"], '<a href="#x"></a>')).svg.hasAttribute("aria-hidden")).toBe(false);
});

it("does not count View as spoken by Review, or by a longer label with a space", async () => {
  for (const name of ["Review", "View details"]) {
    const { svg } = await told(`graph TD\n A[Start]-->B[${name}]`, ["Start", name, "View"]);
    expect(svg.hasAttribute("aria-hidden")).toBe(false);
  }
});

it("keeps the picture when a connection is omitted even if all its labels have been spoken", async () => {
  const edges = Array.from({ length: 51 }, () => " A[Start]-->B[Review]");
  const { svg } = await told(`graph TD\n${edges.join("\n")}`, ["Start", "Review"]);
  expect(svg.hasAttribute("aria-hidden")).toBe(false);
});

it("says how much of a long diagram the list has", async () => {
  const all = Array.from({ length: 60 }, (_, i) => ` N${i}-->N${i + 1}`).join("\n");
  const { lines, text, svg } = await told(`graph TD\n${all}`, ["N60"]);
  expect(lines).toHaveLength(50);
  expect(text).toEqual(["Flow, flowchart, first 50 of 60 lines"]);
  expect(svg.hasAttribute("aria-hidden")).toBe(false);
});

it("takes the author's own title and description, and every label as text", () => {
  const { words, tell } = diagramWords(ctx(), "Flow");
  const box = document.createElement("div");
  box.innerHTML = '<svg aria-roledescription="flowchart-v2" aria-labelledby="t"><title id="t">Our plan</title><desc>Two steps</desc></svg>';
  const vertices = new Map(
    [
      ["A", "Tom &amp; ﬂ°quot¶ßMaiﬂ°quot¶ß<br/><b>now</b>"],
      ["B", "&lt;img src=x&gt; ﬂ°°9829¶ß http\u2060:/\u2060/x"],
    ].map(([id, text]) => [id, { id, text }]),
  );
  tell(box, { getVertices: () => vertices, getEdges: () => [{ start: "A", end: "B", type: "arrow_point", text: "" }] });
  expect([...words.querySelectorAll("p")].map((p) => p.textContent)).toEqual(["Our plan, flowchart", "Two steps"]);
  expect(lines(words)).toEqual(['Tom & "Mai" now to <img src=x> ♥ http://x']);
  expect(words.querySelector("img, b")).toBeNull();
});

it("says the name, not the notation, until the diagram is drawn, and the notation once it can't be", async () => {
  installIO(false);
  const renderDiagram = vi.fn(async () => Promise.reject(new Error("not a diagram")));
  setLazyLoaders({ chart: vi.fn(), diagram: async () => ({ renderDiagram }) });
  const el = renderAttachment(slotAttachment("diagram", { mermaid: "graph TD; A-->B" }), options());
  const source = el.querySelector(".cz-source")!;
  expect(source.getAttribute("aria-hidden")).toBe("true");
  expect(el.querySelector(".cz-chart-words")!.textContent).toMatch(/diagram$/i);
  FakeIO.fireAll();
  await flush();
  await flush();
  expect(source.hasAttribute("aria-hidden")).toBe(false);
  expect(el.querySelector(".cz-note")!.textContent).toBe("Couldn't draw the diagram; showing its source.");
});
