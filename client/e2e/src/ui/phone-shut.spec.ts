// The phone's page stays shut, whatever an artifact leaves in it, and an agent's web page still does all it may.
import { expect, type Frame, type Page, test } from "@playwright/test";
import { countLoads, toPlace } from "./frame-loads.ts";
import { file, FILES, KEY, NONCE, ORIGIN, Phone, SIZES, WEB_PAGE } from "./phone.ts";

const AWAY = "https://away.test";

/** What was asked of another server. */
async function asked(page: Page): Promise<string[]> {
  const out: string[] = [];
  await page.route(`${AWAY}/**`, (route) => {
    out.push(route.request().url());
    return route.fulfill({ contentType: "text/html", body: "Away" });
  });
  return out;
}

const host = (page: Page): Frame => page.frames().find((f) => f.url() === `${ORIGIN}/`)!;

test("an agent's web page sets its own place: by a script, by a link, and with Back", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const sha = "f2".repeat(32);
  FILES[sha] = `<!doctype html><style>section{display:none}section:target{display:block}</style><nav><a href="#two">Two</a></nav>
    <section id="one">First</section><section id="two">Second</section><section id="three">Third</section>
    <script>window.heard = []; addEventListener("hashchange", (e) => heard.push(new URL(e.newURL).hash)); location.hash = "#one";</script>`;
  await phone.open([{ file: { ...file(1, "tabs.html", "text/html"), sha256: sha } }]);
  const web = phone.web.frameLocator("#posts iframe");
  await expect(web.getByText("First")).toBeVisible();
  await expect(phone.web.locator(".cz-page")).not.toHaveClass(/cz-measuring/);
  await web.getByRole("link", { name: "Two" }).click();
  await expect(web.getByText("Second")).toBeVisible();
  await phone.agent().evaluate(() => (location.href = `${location.href.split("#")[0]}#three`));
  await expect(web.getByText("Third")).toBeVisible();
  await phone.agent().evaluate(() => history.back());
  await expect(web.getByText("Second")).toBeVisible();
  await phone.agent().evaluate(() => history.replaceState(null, "", "#one"));
  const seen = () => phone.agent().evaluate(() => [location.hash, ...(window as unknown as { heard: string[] }).heard]);
  await expect.poll(seen).toEqual(["#one", "#one", "#two", "#three", "#two"]);
});

test("a web page may use every name for its own, and is laid out by today's rules without saying so", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const sha = "f4".repeat(32);
  FILES[sha] = `<h1>Report</h1><script>const c = 1, say = 2, page = 3; document.querySelector("h1").textContent = "Ran"</script>`;
  await phone.open([{ file: { ...file(1, "names.html", "text/html"), sha256: sha } }]);
  await expect(phone.web.frameLocator("#posts iframe").getByRole("heading", { name: "Ran" })).toBeVisible();
  expect(await phone.agent().evaluate(() => document.compatMode)).toBe("CSS1Compat");
});

test("a page that leaves its frame is taken out, one that only went to a place of its own stays", async ({ page, browserName }) => {
  await page.clock.install();
  await countLoads(page);
  const phone = new Phone(page, SIZES.phone);
  await phone.open([WEB_PAGE]);
  const frames = phone.web.locator("#posts iframe");
  await expect(phone.web.locator(".cz-page")).not.toHaveClass(/cz-measuring/);
  await toPlace(host(page), browserName, () => phone.agent().evaluate(() => (location.hash = "#list")));
  await expect.poll(() => phone.agent().evaluate(() => location.hash)).toBe("#list");
  await page.clock.runFor(6000);
  await expect(frames).toHaveCount(1);
  await phone.agent().evaluate(() => void Promise.resolve().then(() => (location.href = "data:text/html,<h1>Elsewhere</h1>")));
  // It has five seconds to say that it is there.
  const later = async () => {
    await page.clock.runFor(6000);
    return frames.count();
  };
  await expect.poll(later).toBe(0);
});

test("a tapped link goes to the app and the page goes nowhere; a script's click does nothing", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const out = await asked(page);
  await phone.open([], `<p><a href="${AWAY}/told">Out</a></p>`);
  await phone.web.locator("#posts").evaluate((el, away) => {
    const box = document.createElement("div");
    box.innerHTML = `<svg width="90" height="40"><a xlink:href="${away}/drawing"><rect width="90" height="40"/></a></svg>
      <map name="m"><area shape="rect" coords="0,0,90,40" href="${away}/map"></map><img usemap="#m" width="90" height="40" alt=""
      src="data:image/gif;base64,R0lGODlhAQABAAAAACwAAAAAAQABAAA=">`;
    el.append(box);
    const stopped: boolean[] = [];
    Object.assign(window, { stopped });
    addEventListener("click", (e) => stopped.push(e.defaultPrevented));
  }, AWAY);
  const link = phone.web.getByRole("link", { name: "Out" });
  await link.evaluate((el: HTMLElement) => el.click());
  await link.click();
  await phone.web.locator("rect").click();
  await phone.web.locator("img[usemap]").click({ force: true });
  const opened = () => phone.heard.filter((m) => m.type === "open").map((m) => m.url);
  await expect.poll(opened).toEqual([`${AWAY}/told`, `${AWAY}/map`]);
  expect(await host(page).evaluate(() => (window as unknown as { stopped: boolean[] }).stopped)).toEqual([true, true, true, true]);
  expect(out).toEqual([]);
});

test("the empty document takes its page from the viewer only, not from another web page", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  await phone.open([WEB_PAGE]);
  await expect(phone.web.frameLocator("#posts iframe").getByRole("heading", { name: "Report" })).toBeVisible();
  const at = await host(page).evaluate(
    () =>
      new Promise<number>((done) => {
        const frame = document.createElement("iframe");
        frame.setAttribute("sandbox", "allow-scripts");
        frame.src = "about:blank";
        addEventListener("message", (e) => {
          if (e.source !== frame.contentWindow || e.data !== "cz-page-ready") return;
          done([...Array(window.length).keys()].find((n) => window[n] === frame.contentWindow)!);
        });
        document.body.append(frame);
      }),
  );
  const empty = phone.agent(1);
  await empty.evaluate(() => addEventListener("message", (e) => (document.title = `heard ${e.data}`)));
  await phone.agent(0).evaluate((n) => parent.frames[n]!.postMessage("<h1>Taken</h1>", "*"), at);
  await expect.poll(() => empty.evaluate(() => [document.title, document.body.innerHTML])).toEqual(["heard <h1>Taken</h1>", ""]);
  await host(page).evaluate((n) => window[n]!.postMessage("<h1>Given</h1>", "*"), at);
  await expect(empty.locator("h1")).toHaveText("Given");
});

test("only a closed frame that holds a page of the viewer stays", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  await phone.open([WEB_PAGE]);
  await expect(phone.web.frameLocator("#posts iframe").getByRole("heading", { name: "Report" })).toBeVisible();
  const left = await host(page).evaluate(async (away) => {
    const box = document.createElement("div");
    document.body.append(box);
    const link = `<a target=_top href=${away}/frame>Tap</a>`;
    box.innerHTML = `<iframe sandbox="allow-scripts" title="another page" src="data:text/html,${link}"></iframe>
      <iframe sandbox="allow-scripts" title="none"></iframe><iframe src="about:blank"></iframe><iframe src="data:text/html,${link}"></iframe><iframe srcdoc="${link}"></iframe>
      <iframe sandbox="allow-scripts allow-top-navigation" srcdoc="${link}"></iframe><iframe sandbox="allow-scripts" title="closed" srcdoc="${link}"></iframe>`;
    await Promise.resolve();
    return [...box.querySelectorAll("iframe")].map((f) => f.title);
  }, AWAY);
  expect(left).toEqual(["closed"]);
});

test("neither secret can be read in the page", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const slot = { name: "flow", label: "Flow", block: "diagram", value: { mermaid: "flowchart LR\n  A[Plan] --> B[Ship]" } };
  await phone.open([{ data: { template: "t", version: 1, slots: [slot] } }]);
  // A part of the viewer came by then, too.
  await expect(phone.web.locator(".cz-diagram-canvas svg")).toBeVisible();
  const text = await host(page).evaluate(() => document.documentElement.outerHTML);
  expect([KEY, NONCE].filter((secret) => text.includes(secret))).toEqual([]);
  const carried = () => [...document.querySelectorAll<HTMLElement>("*")].filter((el) => el.nonce).length;
  expect(await host(page).evaluate(carried)).toBe(0);
});

test("a part of the viewer that the server gives leaves no secret either", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  phone.keepsParts = false;
  // Each script element as it is taken out: the secret must have gone from the page with it.
  await page.addInitScript(() => {
    const added: HTMLScriptElement[] = [];
    Object.assign(window, { added });
    new MutationObserver((list) => {
      for (const { addedNodes } of list)
        for (const el of addedNodes) if (el instanceof HTMLScriptElement && el.src.includes("viewer-")) added.push(el);
    }).observe(document, { childList: true, subtree: true });
  });
  const slot = { name: "flow", label: "Flow", block: "diagram", value: { mermaid: "flowchart LR\n  A[Plan] --> B[Ship]" } };
  await phone.open([{ data: { template: "t", version: 1, slots: [slot] } }]);
  await expect(phone.web.locator(".cz-diagram-canvas svg")).toBeVisible();
  const seen = await host(page).evaluate(() => {
    const { added } = window as unknown as { added: HTMLScriptElement[] };
    return [added.length > 0, added.filter((el) => el.isConnected).length, document.querySelectorAll("script").length];
  });
  expect(seen).toEqual([true, 0, 0]);
});

test("HTML that would send the page elsewhere loses that before it is put in", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const out = await asked(page);
  await phone.open([], "<p>Words</p>");
  const found = await host(page).evaluate((away) => {
    const html = `<b>x</b><META http-equiv="refresh" content="0;url=${away}/refresh"><code>&lt;meta&gt;</code>`;
    const box = document.createElement("div");
    document.body.append(box);
    const ways: Record<string, () => void> = {
      innerHTML: () => (box.innerHTML = html),
      outerHTML: () => {
        box.innerHTML = "<i></i>";
        box.firstElementChild!.outerHTML = html;
      },
      insertAdjacentHTML: () => box.insertAdjacentHTML("beforeend", html),
      createContextualFragment: () => box.append(document.createRange().createContextualFragment(html)),
      // Not in every engine.
      ...(box.setHTMLUnsafe && { setHTMLUnsafe: () => box.setHTMLUnsafe(html) }),
      shadow: () => (box.attachShadow({ mode: "open" }).innerHTML = html),
    };
    return Object.entries(ways).map(([name, put]) => {
      box.innerHTML = "";
      put();
      const at = box.shadowRoot ?? box;
      return [name, at.querySelectorAll("meta").length, at.querySelector("b")?.textContent, at.querySelector("code")?.textContent];
    });
  }, AWAY);
  expect(found.map(([name]) => name)).toContain("setHTMLUnsafe");
  expect(found).toEqual(found.map(([name]) => [name, 0, "x", "<meta>"]));
  expect(out).toEqual([]);
});

test("the page itself stops every move to another address", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const out = await asked(page);
  await phone.open([], "<p>Words</p>");
  const stopped = await host(page).evaluate(async (away) => {
    const { navigation } = window as unknown as { navigation: EventTarget };
    const next = () =>
      new Promise<string>((done) => navigation.addEventListener("navigate", (e) => done(`${e.defaultPrevented}`), { once: true }));
    const refresh = next();
    const meta = document.createElement("meta");
    meta.httpEquiv = "refresh";
    meta.content = `0;url=${away}/refresh`;
    document.body.append(meta);
    const said = [await refresh];
    const script = next();
    location.href = `${away}/script`;
    said.push(await script);
    const own = next();
    location.href = "/";
    said.push(await own);
    const place = next();
    location.hash = "#place";
    said.push(await place);
    return said;
  }, AWAY);
  expect(stopped).toEqual(["true", "true", "true", "false"]);
  await expect(phone.web.getByText("Words")).toBeVisible();
  expect(out).toEqual([]);
});
