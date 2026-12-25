import { expect, test } from "../src/fixtures.ts";

// The page's policy blocks other servers; without it, the diagram itself must ask none of them.
test.use({ bypassCSP: true });

const elsewhere = "https://pictures.example/";
const diagrams = {
  label: `graph TD\n A["<img src='${elsewhere}a.png'/> Start"]-->B[End]`,
  "label's style": `graph TD\n A["<span style='background:url(${elsewhere}b.png)'>Start</span>"]-->B[End]`,
  "theme's style": `%%{init: {"themeCSS": ".nodeLabel { background: url(${elsewhere}c.png); }"}}%%\ngraph TD\n A[Start]-->B[End]`,
  "class of a state": `stateDiagram-v2\n classDef far background-image:url(${elsewhere}d.png)\n Start --> End\n class End far`,
  "style with settings inside": `graph TD\n A["<span style='background:url(ht%%{wrap}%%tps:/%%{wrap}%%/pictures.example/g.png)'>Start</span>"]-->B[End]`,
  participant: `sequenceDiagram\n participant A\n participant B\n properties A: {"icon": "${elsewhere}e.png"}\n A->>B: End`,
};

for (const [where, mermaid] of Object.entries(diagrams)) {
  test(`a diagram never asks another server for a picture in a ${where}, also while it is drawn`, async ({ page, cadenza }) => {
    const asked: string[] = [];
    await page.route(`${elsewhere}**`, async (route) => {
      asked.push(route.request().url());
      await route.abort();
    });
    const id = await cadenza.seed.post(`diagram-${where}`, {
      session: "s1",
      title: `Diagram: ${where}`,
      template: "plan",
      data: { diagram: { mermaid } },
    });
    await page.goto(`/a/${id}`);
    const diagram = page.locator(".cz-diagram svg").first();
    await expect(diagram).toContainText("End");
    await expect(diagram.locator("img, image")).toHaveCount(0);
    expect(asked).toEqual([]);
  });
}

// A picture node waits for its picture, so it can't be drawn; the words of an address stay as written.
test("a picture node asks no other server, and an address in a label reads as written", async ({ page, cadenza }) => {
  const asked: string[] = [];
  await page.route(`${elsewhere}**`, async (route) => {
    asked.push(route.request().url());
    await route.abort();
  });
  const node = `graph TD\n A@{ img: "${elsewhere}f.png", label: "Start" }\n A-->B[End]`;
  const words = `graph TD\n A["see https://docs.example/x"]-->B[End]`;
  const first = await cadenza.seed.post("diagram-node", {
    session: "s1",
    title: "Picture node",
    template: "plan",
    data: { diagram: { mermaid: node } },
  });
  await page.goto(`/a/${first}`);
  await expect(page.locator(".cz-diagram .cz-note")).toContainText("Couldn't draw the diagram");
  expect(asked).toEqual([]);
  const second = await cadenza.seed.post("diagram-words", {
    session: "s1",
    title: "Address",
    template: "plan",
    data: { diagram: { mermaid: words } },
  });
  await page.goto(`/a/${second}`);
  await expect(page.locator(".cz-diagram svg").first()).toContainText("https://docs.example/x");
});

// Words that look like the start of an address, two backslashes or an escape are ordinary in a diagram.
const ordinary: Record<string, { mermaid: string; words: string[]; boxes: string; count: number }> = {
  "a class called Http": {
    mermaid: "classDiagram\n class Http\n Http: +get()\n Http <|-- Https\n Https:+tls()",
    words: ["+get()", "+tls()"],
    boxes: ".node",
    count: 2,
  },
  "a state called http": {
    mermaid: "stateDiagram-v2\n [*] --> http\n http: Plain HTTP\n http --> https\n https:With TLS",
    words: ["Plain HTTP", "With TLS"],
    boxes: ".node .nodeLabel",
    count: 2,
  },
  "a message to HTTP": {
    mermaid: "sequenceDiagram\n Client->>HTTP:GET /orders\n HTTP->>Client:200 OK",
    words: ["GET /orders", "200 OK"],
    boxes: "text.actor",
    count: 4, // two participants, each above and below
  },
  "a styled node called http": {
    mermaid: "graph LR\n http:::hot --> app\n classDef hot fill:#f96",
    words: ["http", "app"],
    boxes: ".node",
    count: 2,
  },
  "a formula with a matrix": {
    // Mermaid reads `\\\\` as `\\`, a new row.
    mermaid: String.raw`graph LR; A["$$\begin{bmatrix} 1 & 2 \\\\ 3 & 4 \\\\5 & 6 \end{bmatrix}$$"] --> B[End]`,
    words: ["End"],
    boxes: "mtr",
    count: 3,
  },
  "a path and a literal escape": {
    mermaid: String.raw`graph TD; A["C:\64\reports and literal \x41"]-->B["C:\45files"]`,
    words: [String.raw`C:\64\reports and literal \x41`, String.raw`C:\45files`],
    boxes: ".node",
    count: 2,
  },
};
for (const [what, { mermaid, words, boxes, count }] of Object.entries(ordinary)) {
  test(`${what} is drawn as written`, async ({ page, cadenza }) => {
    const id = await cadenza.seed.post(`diagram-${what}`, { session: "s1", title: what, template: "plan", data: { diagram: { mermaid } } });
    await page.goto(`/a/${id}`);
    const diagram = page.locator(".cz-diagram svg").first();
    for (const w of words) await expect(diagram).toContainText(w);
    await expect(diagram.locator(boxes)).toHaveCount(count);
  });
}
