import type { Browser, Page } from "@playwright/test";
import { Machine, type Session } from "./agent.ts";
import type { Cadenza } from "./fixtures.ts";
import { sessionCookie } from "./owner.ts";
import { exampleData } from "./seed.ts";
import type { Person } from "./seed-people.ts";

const codex: Session = { agent: "codex", id: "together-1", repo: "shop-web" };

/** Long's artifact by Codex, which Mai may edit, open in a browser for each of them. */
export interface TwoPeople {
  readonly long: Person & { readonly page: Page };
  readonly mai: Person & { readonly page: Page };
  /** Posts an artifact of Long's with questions, and lets Mai edit it. */
  post(title: string, ask: object[]): Promise<string>;
  /** Lets Mai edit something of Long's, and she accepts. */
  give(id: string): Promise<void>;
}

/** The page of one of them, on a server that names sharing as a later release of it will. */
async function pageOf(browser: Browser, url: string, person: Person): Promise<Page> {
  const context = await browser.newContext({ baseURL: url, viewport: { width: 1280, height: 800 } });
  await context.addCookies([{ name: sessionCookie, value: person.token, url }]);
  const page = await context.newPage();
  await page.route("**/api/v1/version", async (route) => {
    const response = await route.fetch();
    const version = (await response.json()) as { features?: string[] };
    await route.fulfill({ response, json: { ...version, features: [...(version.features ?? []), "share"] } });
  });
  return page;
}

export async function twoPeople(browser: Browser, cadenza: Cadenza): Promise<TwoPeople> {
  const { server, people } = cadenza;
  const long = await people!.join("long", "Long");
  const mai = await people!.join("mai", "Mai");
  const machine = await Machine.pair(server.url, long, "vm-03", server.dir);
  const give = async (id: string) => {
    await long.client.call("share-give", { params: { id }, body: { to: "@mai", role: "edit" } });
    await mai.client.call("shared-decide", { params: { id }, body: { decision: "always" } });
  };
  return {
    long: { ...long, page: await pageOf(browser, server.url, long) },
    mai: { ...mai, page: await pageOf(browser, server.url, mai) },
    give,
    post: async (title, ask) => {
      const data = JSON.stringify(await exampleData("incident"));
      const args = ["post", "--new", "--title", title, "--template", "incident", "--data", data, "--ask", JSON.stringify(ask)];
      const { thread } = await machine.json<{ thread: string }>(codex, args);
      await give(thread);
      return thread;
    },
  };
}
