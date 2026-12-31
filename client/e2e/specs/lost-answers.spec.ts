import { createServer, request, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import { expect, test, type Page } from "@playwright/test";
import { sessionCookie, signInOwner, type Owner } from "../src/owner.ts";
import { freePort, startServer, type OwnServer } from "../src/server.ts";

// A proxy in front of the server answers in its place, or loses the server's answer: nothing is taken for done that
// isn't, and nothing is done twice.

type Spoil = (req: IncomingMessage, res: ServerResponse) => void;

let server: OwnServer;
let owner: Owner;
let proxy: Server;
let at: string;
/** What the proxy does with the requests it doesn't just pass on. */
let spoil: { method: string; path: RegExp; how: Spoil } | undefined;
let spoiled = 0;

/** Passes a request on; heard gets the server's answer instead of the browser. */
function forward(req: IncomingMessage, res: ServerResponse, heard?: () => void) {
  const to = new URL(server.url);
  const on = request({ host: to.hostname, port: to.port, method: req.method, path: req.url, headers: req.headers }, (answer) => {
    if (heard) return void answer.resume().on("end", heard);
    res.writeHead(answer.statusCode ?? 502, answer.headers);
    answer.pipe(res);
  });
  on.on("error", () => res.destroy());
  req.pipe(on);
}

const page200: Spoil = (req, res) =>
  void req.resume().on("end", () => {
    res.writeHead(200, { "Content-Type": "text/html" });
    res.end("<!doctype html><title>Please wait</title>");
  });
const cutConnection: Spoil = (req) => void req.socket.destroy();
/** The server did it, and nobody hears of it. */
const answerLost: Spoil = (req, res) => forward(req, res, () => req.socket.destroy());

test.beforeAll(async () => {
  const port = await freePort();
  at = `http://127.0.0.1:${port}`;
  server = await startServer({ CADENZA_PUBLIC_URL: at });
  owner = await signInOwner(server.url);
  proxy = createServer((req, res) => {
    if (spoil && req.method === spoil.method && spoil.path.test(req.url ?? "")) {
      spoiled++;
      return spoil.how(req, res);
    }
    forward(req, res);
  });
  await new Promise<void>((up) => proxy.listen(port, "127.0.0.1", up));
});
test.beforeEach(() => {
  spoil = undefined;
  spoiled = 0;
});
test.afterAll(async () => {
  proxy?.closeAllConnections();
  proxy?.close();
  await server?.stop();
});

const signedIn = (page: Page) => page.context().addCookies([{ name: sessionCookie, value: owner.token, url: at }]);

test("a page in place of the storage's answer isn't an upload, and Done uploads the file once it can", async ({ page }) => {
  await signedIn(page);
  await page.goto(at);
  // An empty library greets first.
  await page.getByRole("button", { name: "Not now" }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("menuitem", { name: "Upload files" }).click();
  await (await chooser).setFiles({ name: "words.txt", mimeType: "text/plain", buffer: Buffer.from("some words") });
  spoil = { method: "PUT", path: /^\/blob\//, how: page200 };
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Done", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText("Upload failed");
  await expect(dialog.getByText("· uploaded")).toHaveCount(0);
  spoil = undefined;
  await dialog.getByRole("button", { name: "Done", exact: true }).click();
  await expect(page).toHaveURL(/\/a\/t_/);
});

test("one press of Sign in whose answers get lost makes one device", async ({ page }) => {
  await page.goto(at);
  const before = (await owner.client.call("signin-devices")).devices.length;
  await page.getByLabel("Password").fill("e2e owner password, not a secret");
  spoil = { method: "POST", path: /\/auth\/login$/, how: answerLost };
  await page.getByRole("button", { name: /^Sign in/ }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  // A browser may send the POST again on its own. Even before the second press there must be exactly one new device.
  expect(spoiled).toBeGreaterThanOrEqual(1);
  expect((await owner.client.call("signin-devices")).devices).toHaveLength(before + 1);
  spoil = undefined;
  await page.getByRole("button", { name: /^Sign in/ }).click();
  await expect(page.getByRole("searchbox", { name: "Find an artifact" })).toBeVisible();
  expect((await owner.client.call("signin-devices")).devices).toHaveLength(before + 1);
});

test("a new note written while the connection was cut is there after a reload", async ({ page }) => {
  await signedIn(page);
  await page.goto(`${at}/new`);
  const text = page.getByRole("textbox", { name: "Note text" });
  await expect(text).toBeVisible();
  spoil = { method: "POST", path: /\/drafts/, how: cutConnection };
  await text.press("Enter");
  await text.pressSequentially("Words from the train");
  await expect(page.getByRole("button", { name: "Not saved. Try again" })).toBeVisible();
  // Its first line is empty, and the first words name it all the same.
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Words from the train");
  spoil = undefined;
  await page.reload();
  await expect(text).toContainText("Words from the train");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Words from the train");
  await page.goto(at);
  await expect(page.getByRole("link", { name: "Words from the train" })).toHaveCount(1);
});
