// An agent's web page asks the browser to connect to nobody and to go nowhere, also where its text becomes other elements
// each time it is read: in a srcdoc, and written into an empty document, where one without a doctype is read by other rules.
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { e2eDir } from "../paths.ts";

/** Text the first reading takes for a style's; the next one closes the formula and reads it as the page's. */
const later = (html: string) => `<form><math><mtext></form><form><mglyph><style></math>${html}`;
const deep = (levels: number, html: string): string => html + (levels ? later(`</form>${deep(levels - 1, html)}`) : "");
const quoted = (html: string) => html.replaceAll("&", "&amp;").replaceAll('"', "&quot;");
const hidden = (html: string) => `<noscript><style></noscript>${html}</style></noscript>`;

const PAGES: Record<string, (hint: string) => string> = {
  "in the text": (hint) => hint,
  "in what a page without scripts shows": hidden,
  "in a part with a tree of its own": (hint) => `<div><template shadowrootmode="open">${hint}</template></div>`,
  "in a page in the page": (hint) => `<iframe srcdoc="${quoted(hint)}"></iframe>`,
  "only when read again": later,
  "each time it is read": (hint) => deep(3, hint),
  "only when read again, in a page in the page": (hint) => `<iframe srcdoc="${quoted(later(hint))}"></iframe>`,
  "before frames take the place of a page in the page": (hint) =>
    `<iframe srcdoc="${quoted(`<div><noscript><p title="</noscript>${hint}"></noscript><frameset><frame></frameset>`)}"></iframe>`,
};

type Api = { sandboxSrcdoc(html: string, look: string, still: boolean): string };

/** What the viewer puts in a page's frame, "" when it refuses. */
const made = (page: Page, html: string, still = false) =>
  page.evaluate(
    ([html, still]) => {
      try {
        return (window as unknown as { CadenzaViewer: Api }).CadenzaViewer.sandboxSrcdoc(html, "", still);
      } catch (e) {
        if (!String(e).includes("differently")) throw e;
        return "";
      }
    },
    [html, still] as const,
  );

/** Puts a text in a frame both ways the apps do: how many hints the browser came by, also in what it dropped again. */
const hintsIn = (page: Page, text: string) =>
  page.evaluate(async (text) => {
    const loads: Promise<unknown>[] = [];
    const seen = new Set<Node>();
    const look = async (node: Node): Promise<void> => {
      if (node instanceof node.ownerDocument!.defaultView!.HTMLIFrameElement && node.srcdoc) {
        if (node.contentDocument?.URL !== "about:srcdoc" || node.contentDocument.readyState !== "complete")
          await new Promise((done) => node.addEventListener("load", done, { once: true }));
        await look(node.contentDocument!.documentElement);
      }
      const el = node as Element;
      if (el.matches?.("link[rel=preconnect],meta[http-equiv=refresh]")) seen.add(el);
      for (const child of [...node.childNodes, ...(el.shadowRoot?.childNodes ?? [])]) await look(child);
    };
    const frame = () => document.body.appendChild(document.createElement("iframe"));
    const written = frame().contentDocument!;
    written.open();
    const watch = new MutationObserver(() => undefined);
    watch.observe(written, { childList: true, subtree: true });
    written.write(text);
    const added = watch.takeRecords().flatMap((record) => [...record.addedNodes]);
    written.close();
    for (const node of added) loads.push(look(node));
    const srcdoc = document.createElement("iframe");
    srcdoc.srcdoc = text;
    document.body.append(srcdoc);
    await look(srcdoc);
    await Promise.all(loads);
    return seen.size;
  }, text);

/** The page's text as a reading without scripts leaves it. */
const readOnce = (page: Page, text: string) =>
  page.evaluate((text) => {
    const read = (html: string): string => {
      const doc = new DOMParser().parseFromString(html, "text/html");
      for (const frame of doc.querySelectorAll("iframe")) frame.srcdoc = read(frame.srcdoc);
      return doc.documentElement.outerHTML;
    };
    return read(text);
  }, text);

const open = async (page: Page) => {
  await page.route("https://cadenza.test/", (route) => route.fulfill({ contentType: "text/html", body: "<!doctype html><body>" }));
  await page.goto("https://cadenza.test/");
  await page.addScriptTag({ path: join(e2eDir, "../packages/viewer/dist/viewer.js") });
};

/** The refresh waits longer than the test, so the frame can still be looked at. */
const HINTS = {
  hint: "<link rel=preconnect href=https://other.test>",
  refresh: "<meta http-equiv=refresh content=900;url=https://other.test>",
};
const CASES = Object.entries(HINTS).flatMap(([what, hint]) =>
  Object.entries(PAGES).map(([where, make]) => ({ name: `${what} ${where}`, html: make(hint) })),
);

for (const { name, html } of CASES)
  test(`takes out a ${name}`, async ({ page }) => {
    await open(page);
    // The page as it came, or as one of the next readings leaves it, does have it.
    let [text, before] = [html, 0];
    for (let reading = 0; reading < 5 && !before; reading++) {
      before = await hintsIn(page, text);
      text = await readOnce(page, text);
    }
    expect(before).toBeGreaterThan(0);
    for (const still of [false, true]) {
      const text = await made(page, html, still);
      expect(text).toContain("Content-Security-Policy");
      expect(await hintsIn(page, text)).toBe(0);
    }
  });

test("a refresh reaches nobody, and the page stays", async ({ page }) => {
  let asked = 0;
  await page.route("https://other.test/**", (route) => {
    asked++;
    return route.fulfill({ contentType: "text/html", body: "elsewhere" });
  });
  await open(page);
  const text = await made(
    page,
    "<meta http-equiv=refresh content=0;url=https://other.test/><p>Report</p><script>document.title = 'ran'</script>",
  );
  const show = (id: string, srcdoc: string) =>
    page.evaluate(
      ([id, srcdoc]) => {
        const frame = document.body.appendChild(Object.assign(document.createElement("iframe"), { id, srcdoc }));
        frame.setAttribute("sandbox", "allow-scripts");
      },
      [id, srcdoc] as const,
    );
  await show("ours", text);
  // One that keeps its refresh, put in after ours, has left by the time ours is looked at.
  await show("other", "<meta http-equiv=refresh content=0;url=https://other.test/>");
  await expect(page.frameLocator("#other").locator("body")).toHaveText("elsewhere");
  await expect(page.frameLocator("#ours").locator("p")).toHaveText("Report");
  expect(asked).toBe(1);
});

test("a page that reads differently each time isn't shown, an ordinary one is as it was", async ({ page }) => {
  await open(page);
  expect(await made(page, deep(12, "<link rel=preconnect>"))).toBe("");
  const text = await made(page, "<h1>Plan</h1><p>One<table><tr><td>Two</table><pre>\n\n\nThree</pre>");
  expect(text.slice(text.indexOf("<body>"))).toBe(
    "<body><h1>Plan</h1><p>One<table><tbody><tr><td>Two</td></tr></tbody></table></p><pre>\n\nThree</pre></body></html>",
  );
});
