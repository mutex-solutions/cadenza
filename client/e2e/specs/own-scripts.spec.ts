// Only our own scripts run around an artifact: on the phone's page, in the
// web app and on a copy's pages. An agent's web page runs its scripts in its closed frame and nowhere else.
import { expect, test, type Page } from "@playwright/test";
import { fromHost, jsCall, type HostPost } from "../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml } from "../../apps/mobile/src/lib/hostHtml.ts";
import { Machine, type Session } from "../src/agent.ts";
import { ways, whatRuns } from "../src/leftMarkup.ts";
import { signInOwner, sessionCookie, type Owner } from "../src/owner.ts";
import { greyPng } from "../src/png.ts";
import { signUpPerson } from "../src/seed-people.ts";
import { startServer, startShareHost, type RunningServer } from "../src/server.ts";
import { startSmtpSink, type SmtpSink } from "../src/smtp-sink.ts";

const session: Session = { agent: "claude-code", id: "own-scripts", repo: "cadenza" };
const NAME = `<img src=x onerror="top.postMessage('ran name','*')">`;
const PLACES = [
  '[data-block="text"] .cz-md',
  '[data-block="table"] .cz-table td',
  ".cz-chart-canvas",
  ".cz-diagram-canvas",
  '[data-block="image"]',
  ".cz-page",
];

let sink: SmtpSink;
let server: RunningServer;
let host: RunningServer;
let owner: Owner;
let bao: { token: string };
let id: string;
let links: { person: string; everybody: string };

test.describe.configure({ mode: "default" });

test.beforeAll(async () => {
  test.setTimeout(90_000);
  sink = await startSmtpSink();
  server = await startServer({
    CADENZA_MODE: "",
    CADENZA_SMTP_URL: sink.url,
    CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
    CADENZA_SIGNUP: "open",
    CADENZA_WEB_SOURCES: "off",
  });
  host = await startShareHost();
  owner = await signInOwner(server.url);
  const { client } = owner;
  await client.call("server-mode-set", { body: { mode: "public" } });
  await client.call("people-set", { body: { handle: "yuki", name: "You" } });
  const hostOwner = await signInOwner(host.url, host.log());
  const { key } = await hostOwner.client.call("host-key-add", { body: { label: "e2e share host" } });
  const { id: host_id } = await client.call("share-host-add", { body: { name: "Share host", url: host.url, key } });
  const person = await signUpPerson(server.url, sink, "bao", { name: "Bao Nguyen", email: "bao@acme.dev" });
  bao = person;
  const machine = await Machine.pair(server.url, owner, "own-scripts", server.dir);
  const image = await machine.file(session, "shot.png", greyPng(60, 40));
  const web = await machine.file(
    session,
    "page.html",
    `<!doctype html><h1>Report</h1><button onclick="this.textContent='Pressed'">Press</button><script>document.querySelector("h1").textContent = "Ran"</script>`,
  );
  const blocks = [
    { name: "words", block: "text", value: `Words ${NAME}` },
    { name: "rows", block: "table", value: { columns: [NAME, "B"], rows: [[NAME, "2"]] } },
    {
      name: "bars",
      block: "chart",
      value: {
        mark: "bar",
        data: { values: [{ title: NAME, n: 3 }] },
        encoding: { x: { field: "title", type: "nominal", title: NAME }, y: { field: "n", type: "quantitative" } },
      },
    },
    { name: "steps", block: "diagram", value: { mermaid: `graph TD\n A["${NAME.replaceAll('"', "'")}"] --> B["$$x^2$$"]` } },
    { name: "shot", block: "image", value: { file: image, alt: NAME } },
    { name: "page", block: "webpage", value: { file: web } },
  ];
  const data = JSON.stringify({ $pages: [{ id: "all", title: "All", blocks }] });
  ({ thread: id } = await machine.json<{ thread: string }>(session, ["post", "--new", "--title", "Own scripts", "--data", data]));
  const published = await client.call("copy-publish", { params: { id }, body: { host_id } });
  const sent = await client.call("copy-send", { params: { id }, body: { to: "@bao" } });
  for (const it of (await person.client.call("shared", {})).items)
    await person.client.call("shared-decide", { params: { id: it.id }, body: { decision: "always" } });
  links = { everybody: new URL(published.link!, host.url).href, person: new URL(sent.link!, server.url).href };
});

test.afterAll(async () => {
  await server?.stop();
  await host?.stop();
  await sink?.stop();
});

/** Hears what runs while the artifact is drawn, before anything is left in it. */
async function listens(page: Page): Promise<() => Promise<string[]>> {
  await page.addInitScript(() => {
    const ran: string[] = [];
    Object.assign(window, { heardRunning: ran });
    addEventListener("message", (e) => typeof e.data === "string" && e.data.startsWith("ran ") && ran.push(e.data));
  });
  return () => page.evaluate(() => (window as unknown as { heardRunning: string[] }).heardRunning);
}

async function drawn(page: Page, webPageRuns: boolean) {
  for (const place of PLACES) await page.locator(place).first().scrollIntoViewIfNeeded();
  await expect(page.locator(".cz-chart-canvas svg").first()).toBeVisible({ timeout: 15_000 });
  await expect(page.locator(".cz-diagram-canvas svg").first()).toBeVisible({ timeout: 20_000 });
  const web = page.frameLocator(".cz-page iframe");
  await expect(web.getByRole("heading", { name: webPageRuns ? "Ran" : "Report" })).toBeVisible();
  if (!webPageRuns) return;
  await web.getByRole("button").click();
  await expect(web.getByRole("button", { name: "Pressed" })).toBeVisible();
}

const nothing = Object.fromEntries(PLACES.map((place) => [place, []]));

test("everything left in a page without rules runs, so the tests below look for the right things", async ({ page, browserName }) => {
  await page.route("https://plain.test/", (route) => route.fulfill({ contentType: "text/html", body: "<!doctype html><main></main>" }));
  await page.goto("https://plain.test/");
  expect(await whatRuns(page, ["main"])).toEqual({ main: ways(browserName) });
});

test("nothing left in an artifact runs in the phone's page, and its web page still does", async ({ page }) => {
  const heard = await listens(page);
  const { posts } = await owner.client.call("thread-view", { params: { id } });
  const KEY = "phone-test";
  let ready = () => {};
  const loaded = new Promise<void>((done) => (ready = done));
  await page.exposeFunction("toApp", async (raw: string) => {
    const m = fromHost(raw, KEY);
    if (m?.type === "ready") ready();
    if (m?.type === "part") await page.evaluate(jsCall("part", m.name, null));
    if (m?.type !== "resolve") return;
    const { url } = await owner.client.call("file-url", { params: { sha256: m.sha256 } });
    await page.evaluate(jsCall("resolved", m.id, new URL(url, server.url).href));
  });
  await page.addInitScript(() => {
    const { toApp } = window as unknown as { toApp: (raw: string) => void };
    Object.assign(window, { ReactNativeWebView: { postMessage: toApp } });
  });
  const url = `${server.url}/phone-page`;
  const body = buildHostHtml({ serverUrl: server.url, theme: "light", key: KEY, nonce: "phone-nonce" });
  await page.route(url, (route) => route.fulfill({ contentType: "text/html", body }));
  await page.goto(url);
  await loaded;
  await page.evaluate(jsCall("render", posts as HostPost[]));
  await drawn(page, true);
  expect(await heard()).toEqual([]);
  expect(await whatRuns(page, PLACES)).toEqual(nothing);
});

test("nothing left in an artifact runs in the web app, and its web page still does", async ({ context, page }) => {
  await context.addCookies([{ name: sessionCookie, value: owner.token, url: server.url }]);
  const heard = await listens(page);
  await page.goto(`${server.url}/a/${id}`);
  await drawn(page, true);
  expect(await heard()).toEqual([]);
  expect(await whatRuns(page, PLACES)).toEqual(nothing);
});

for (const who of ["person", "everybody"] as const)
  test(`nothing left in an artifact runs on the page of a copy for ${who}`, async ({ context, page }) => {
    if (who === "person") await context.addCookies([{ name: sessionCookie, value: bao.token, url: server.url }]);
    const heard = await listens(page);
    await page.goto(links[who]);
    await drawn(page, false);
    expect(await heard()).toEqual([]);
    expect(await whatRuns(page, PLACES)).toEqual(nothing);
  });
