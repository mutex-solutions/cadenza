/**
 * The web app at an HTTPS address, as keys for agents need it. The address exists only in the test's browser: the pages
 * and most calls come from the test's own server, and the calls about keys from the stub, which can lie.
 */
import type { Page } from "@playwright/test";
import { stubPlace, type KeyStub } from "@cadenza/key-card/test/stub";
import type { Cadenza } from "./fixtures.ts";
import { sessionCookie } from "./owner.ts";

/** Everything that left the page or was logged in it, for a search. */
export type Trail = string[];

export async function serveKeys(page: Page, cadenza: Cadenza, stub: KeyStub, features = ["agent-keys-v3"]): Promise<Trail> {
  const trail: Trail = [];
  const { url, token } = { url: cadenza.server.url, token: cadenza.owner.token };
  page.on("console", (m) => trail.push(m.text()));
  page.on("pageerror", (e) => trail.push(String(e)));
  await page.route(`${stubPlace.server}/**`, async (route) => {
    const request = route.request();
    const { pathname, search } = new URL(request.url());
    trail.push(`${request.method()} ${request.url()}`, JSON.stringify(request.headers()), request.postData() ?? "");
    const reply = stub.answer(request.method(), pathname, request.postData() ? request.postDataJSON() : undefined);
    if (reply) return route.fulfill({ status: reply.status, json: reply.body });
    // A stream would keep the route open; the app asks again in its own time.
    if (request.headers().accept?.includes("event-stream")) return route.abort();
    const headers = { ...request.headers(), cookie: `${sessionCookie}=${token}`, origin: url, host: new URL(url).host };
    const response = await route.fetch({ url: url + pathname + search, headers }).catch(() => undefined);
    if (!response) return route.abort();
    if (pathname === "/api/v1/version") return route.fulfill({ response, json: { ...(await response.json()), features } });
    if (pathname === "/api/v1/me") return route.fulfill({ response, json: { ...(await response.json()), owner_id: stubPlace.account } });
    return route.fulfill({ response });
  });
  return trail;
}

export const openKeys = (page: Page, part = "") => page.goto(`${stubPlace.server}/settings/agent-keys/${part}`);

/** All that this browser keeps for the address, and the page as it stands. */
export async function keptIn(page: Page): Promise<string> {
  const kept = await page.evaluate(async () => {
    const all: unknown[] = [{ ...localStorage }, { ...sessionStorage }, document.cookie, location.href, document.documentElement.outerHTML];
    all.push(Array.from(document.querySelectorAll("input"), (i) => i.value));
    for (const { name = "" } of await indexedDB.databases()) {
      const db = await new Promise<IDBDatabase>((done, fail) => {
        const ask = indexedDB.open(name);
        ask.onsuccess = () => done(ask.result);
        ask.onerror = () => fail(ask.error ?? new Error("no database"));
      });
      for (const store of Array.from(db.objectStoreNames))
        all.push(
          await new Promise((done) => {
            const ask = db.transaction(store).objectStore(store).getAll();
            ask.onsuccess = () => done(ask.result);
          }),
        );
      db.close();
    }
    return JSON.stringify(all);
  });
  return kept;
}
