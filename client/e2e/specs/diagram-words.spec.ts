// What a screen reader gets of a diagram, in each engine.
import { expect, test } from "../src/fixtures.ts";
import type { Cadenza } from "../src/fixtures.ts";

const seed = (cadenza: Cadenza, title: string, mermaid: string) =>
  cadenza.seed.post(`words-${title}`, { session: "s1", title, template: "plan", data: { diagram: { mermaid } } });

test("a diagram has a name and its connections as a list, and the picture is not read a second time", async ({ page, cadenza }) => {
  const source = 'graph TD\n A["Tom &amp; Mai<br/>start"] -->|<b>yes</b>| B[Review]\n B -.-> C[Ship it]\n subgraph Team\n B\n end';
  const id = await seed(cadenza, "Flow", source);
  await page.goto(`/a/${id}`);
  const diagram = page.locator(".cz-diagram");
  await expect(diagram.locator("svg").first()).toBeVisible();
  await expect(diagram).toMatchAriaSnapshot(`
    - paragraph: /^[^,]+, flowchart$/
    - list:
      - /children: equal
      - listitem: "Tom & Mai start to Review: yes"
      - listitem: Review to Ship it
      - listitem: "Inside Team: Review"
  `);
  const tree = await diagram.ariaSnapshot();
  expect(tree.match(/Ship it/g)).toHaveLength(1);
  expect(tree).not.toMatch(/graph TD|-->/);
  await expect(diagram.locator(".cz-chart-words b")).toHaveCount(0);
});

test("View remains accessible after the first fifty connections to Review boxes", async ({ page, cadenza }) => {
  const edges = Array.from({ length: 50 }, (_, i) => ` A[Start]-->B${i}[Review ${i}]`);
  const id = await seed(cadenza, "Long", ["graph TD", ...edges, " A-->Last[View]"].join("\n"));
  await page.goto(`/a/${id}`);
  const diagram = page.locator(".cz-diagram");
  await expect(diagram.getByRole("listitem")).toHaveCount(50);
  await expect(diagram.locator(".cz-chart-words").getByRole("paragraph")).toHaveText(/first 50 of 51 lines/);
  const picture = diagram.locator("svg").first();
  await expect(picture).toHaveAccessibleName("Diagram, flowchart");
  await expect(picture).toMatchAriaSnapshot(`
    - paragraph: /^View$/
  `);
});

test("messages between two sides are listed in their order", async ({ page, cadenza }) => {
  const id = await seed(
    cadenza,
    "Calls",
    "sequenceDiagram\n Client->>Server: GET /orders\n loop each page\n Server-->>Client: 200 OK\n end",
  );
  await page.goto(`/a/${id}`);
  const diagram = page.locator(".cz-diagram");
  await expect(diagram.locator("svg").first()).toBeVisible();
  await expect(diagram.getByRole("listitem")).toHaveText([
    "Client to Server: GET /orders",
    "loop [each page]",
    "Server to Client: 200 OK",
    "end of loop",
  ]);
  await expect(diagram.locator("svg").first()).toHaveAttribute("aria-hidden", "true");
});

test("a diagram without connections has its name and says so, and its picture keeps its words", async ({ page, cadenza }) => {
  const id = await seed(cadenza, "Pets", 'pie title Pets we have\n "Dogs" : 3\n "Cats" : 1');
  await page.goto(`/a/${id}`);
  const diagram = page.locator(".cz-diagram");
  await expect(diagram.locator("svg").first()).toBeVisible();
  await expect(diagram).toMatchAriaSnapshot(`
    - paragraph: /, pie chart$/
    - paragraph: Its connections can't be listed. Only the words in the picture can be read out.
  `);
  expect(await diagram.ariaSnapshot()).toContain("Dogs");
});

test.describe("without the service worker, whose requests a test can't hold back in WebKit", () => {
  test.use({ serviceWorkers: "block" });

  test("before a diagram is drawn its name is read, not its notation", async ({ page, cadenza }) => {
    const id = await seed(cadenza, "Slow", "graph TD\n A[Start]-->B[End]");
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    await page.route(/\/assets\/(diagram|mermaid)[^/]*\.js$/, async (route) => {
      await held;
      await route.fallback();
    });
    try {
      await page.goto(`/a/${id}`);
      const diagram = page.locator(".cz-diagram");
      await diagram.scrollIntoViewIfNeeded();
      await expect(diagram.locator(".cz-source")).toBeVisible();
      await expect(diagram.getByRole("status")).toHaveText("Drawing diagram…");
      const tree = await diagram.ariaSnapshot();
      expect(tree).toMatch(/paragraph: .*diagram/i);
      expect(tree).not.toMatch(/graph TD|--/);
      release();
      await expect(diagram.getByRole("listitem")).toHaveText(["Start to End"]);
    } finally {
      release();
    }
  });
});
