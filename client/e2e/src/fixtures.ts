import { test as base, expect } from "@playwright/test";
import { App } from "./app.ts";
import { signInOwner, sessionCookie, type Owner } from "./owner.ts";
import { knownGaps, missing, type Screen } from "./screens.ts";
import { seedScenario, type Seeded } from "./seed.ts";
import { seedShareHost } from "./seed-share.ts";
import { startPeopleServer } from "./seed-people.ts";
import { startServer, type RunningServer } from "./server.ts";
import { loadStack, stackMode, stackOwner, stackSeed, type Stack } from "./modes/stack.ts";

/** One real server per Playwright worker, seeded with the mock's scenario. */
export interface Cadenza {
  readonly server: RunningServer;
  readonly owner: Owner;
  readonly seed: Seeded;
  /** Set when the suite runs against a mode stack (CADENZA_E2E_MODE). */
  readonly stack?: Stack;
}

interface WorkerFixtures {
  cadenza: Cadenza;
}

interface TestFixtures {
  app: App;
  serverLog: void;
}

/**
 * Tests share their worker's server: a test that changes something (answers,
 * approves, renames) undoes it or works on something only it uses, such as
 * an artifact it posts itself with `cadenza.seed.post`.
 */
export const test = base.extend<TestFixtures, WorkerFixtures>({
  cadenza: [
    async ({}, use) => {
      if (stackMode) {
        // A running mode stack (scripts/modes): already seeded, shared by every worker.
        const stack = loadStack(stackMode);
        const server = { url: stack.api, dir: stack.dir, log: () => "", stop: async () => {} };
        await use({ server, owner: stackOwner(stack), seed: stackSeed(stack), stack });
        return;
      }
      const server = await startServer();
      let seed: Seeded | undefined;
      try {
        const owner = await signInOwner(server.url);
        const scenario = await seedScenario(server.url, owner, server.dir);
        // The share host is another server: started here, so it stops with this one.
        seed = { ...scenario, host: await seedShareHost(owner, scenario.own.u1) };
        await use({ server, owner, seed });
      } finally {
        await seed?.host?.server.stop();
        await server.stop();
      }
    },
    { scope: "worker", timeout: 60_000 },
  ],
  baseURL: async ({ cadenza }, use) => use(cadenza.stack?.web ?? cadenza.server.url),
  context: async ({ context, cadenza }, use) => {
    // The session cookie belongs to the API host (a separate one when hosted).
    // Over HTTPS the server reads only the __Host- name, which must be Secure.
    const https = cadenza.server.url.startsWith("https:");
    await context.addCookies([
      { name: https ? `__Host-${sessionCookie}` : sessionCookie, value: cadenza.owner.token, url: cadenza.server.url, secure: https },
    ]);
    await use(context);
  },
  app: async ({ page, cadenza }, use) => use(new App(page, cadenza)),
  serverLog: [
    async ({ cadenza }, use, info) => {
      const from = cadenza.server.log().length;
      await use();
      if (info.status !== info.expectedStatus) await info.attach("server.log", { body: cadenza.server.log().slice(from) });
    },
    { auto: true },
  ],
});

export { expect };

/**
 * The people cases' tests: their worker serves a Public-mode server where
 * other people share with you (seed-people.ts) instead of the mock's
 * Local-mode scenario. Not against a mode stack, which has no such people.
 */
export const peopleTest = test.extend<object, WorkerFixtures>({
  cadenza: [
    async ({}, use) => {
      const people = await startPeopleServer();
      try {
        await use({ server: people.server, owner: people.owner, seed: people.seed });
      } finally {
        await people.stop();
      }
    },
    { scope: "worker", timeout: 60_000 },
  ],
});

type Body = Parameters<typeof test>[2];

/**
 * One case of the test guide (design/test-guide.html). The title starts with
 * the case id; a case whose screens main does not have yet is test.fixme.
 */
export function guideCase(id: string, title: string, needs: readonly Screen[], body: Body, on: typeof test = test): void {
  const name = `${id}: ${title}`;
  const gaps = missing(needs);
  const annotation = [{ type: "case", description: id }];
  if (gaps.length > 0) annotation.push({ type: "needs", description: gaps.join(", ") });
  const gap = knownGaps[id];
  if (gap) annotation.push({ type: "gap", description: gap });
  const details = { tag: needs.map((s) => `@${s}`), annotation };
  if (gaps.length > 0 || gap) on.fixme(name, details, body);
  else on(name, details, body);
}

/** A case only a person or the native app can check; listed in the report with the reason. */
export function manualCase(id: string, title: string, reason: string): void {
  test.skip(
    `${id}: ${title}`,
    {
      annotation: [
        { type: "case", description: id },
        { type: "manual", description: reason },
      ],
    },
    () => {},
  );
}
