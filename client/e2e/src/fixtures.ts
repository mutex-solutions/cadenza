import { test as base, expect } from "@playwright/test";
import { App } from "./app.ts";
import { signInOwner, sessionCookie, type Owner } from "./owner.ts";
import { knownGaps, missing, type Screen } from "./screens.ts";
import { emptySeed, seedScenario, type Seeded } from "./seed.ts";
import { mutexInBrowser, startMutex, type Mutex } from "./seed-mutex.ts";
import { seedShareHost } from "./seed-share.ts";
import { keepFromCrashing } from "./firefox.ts";
import { startPeopleServer, type PeopleServer } from "./seed-people.ts";
import { startServer, type OwnServer, type RunningServer } from "./server.ts";
import { loadStack, stackMode, stackOwner, stackSeed, type Stack } from "./modes/stack.ts";

/** One real server per Playwright worker, seeded with the scenario. */
export interface Cadenza {
  readonly server: RunningServer;
  readonly owner: Owner;
  readonly seed: Seeded;
  /** Set when the suite runs against a mode stack (CADENZA_E2E_MODE). */
  readonly stack?: Stack;
  /** The people server's accounts (peopleTest only). */
  readonly people?: PeopleServer;
  /** The second source (sourcesTest only). */
  readonly mutex?: Mutex;
  /** Puts the servers and the seed back as the worker started with them; not on a mode stack, which every run shares. */
  readonly startOver?: () => Promise<void>;
}

interface WorkerFixtures {
  cadenza: Cadenza;
}

interface TestFixtures {
  app: App;
  fresh: void;
  serverLog: void;
}

/**
 * Remembers the servers and the seed as they are now. The function it returns puts them back before every test but
 * the worker's first, which finds them untouched.
 */
async function startsOver(servers: OwnServer[], seed: Seeded): Promise<() => Promise<void>> {
  const { ids, questions } = structuredClone({ ids: seed.ids, questions: seed.questions });
  const back = await Promise.all(servers.map((s) => s.keep()));
  let used = false;
  return async () => {
    if (used) {
      await Promise.all(back.map((b) => b()));
      putBack(seed.ids, ids);
      putBack(seed.questions, questions);
    }
    used = true;
  };
}

function putBack(now: Record<string, string>, before: Record<string, string>): void {
  for (const key of Object.keys(now)) delete now[key];
  Object.assign(now, before);
}

/**
 * Tests share their worker's server, one after the other. Each starts with the seed and nothing else, whatever the
 * tests before it posted, answered, renamed or set (`fresh`). On a mode stack nothing is put back.
 */
export const test = base.extend<TestFixtures, WorkerFixtures>({
  cadenza: [
    async ({}, use) => {
      if (stackMode) {
        // A running mode stack (scripts/modes): already seeded, shared by every worker.
        const stack = loadStack(stackMode);
        const server = {
          url: stack.api,
          dir: stack.dir,
          log: () => "",
          stop: async () => {},
        };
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
        const startOver = await startsOver([server, seed.host!.server], seed);
        await use({ server, owner, seed, startOver });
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
    await keepFromCrashing(context);
    await context.addCookies([
      { name: https ? `__Host-${sessionCookie}` : sessionCookie, value: cadenza.owner.token, url: cadenza.server.url, secure: https },
    ]);
    await use(context);
  },
  app: async ({ page, cadenza }, use) => use(new App(page, cadenza)),
  // Before the test and not after it: by then nothing of the test before is still open. Its time is not the test's.
  fresh: [
    async ({ cadenza }, use) => {
      await cadenza.startOver?.();
      await use();
    },
    { auto: true, timeout: 30_000 },
  ],
  serverLog: [
    async ({ cadenza, fresh: _ }, use, info) => {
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
 * other people share with you (seed-people.ts) instead of the
 * Local-mode scenario. Not against a mode stack, which has no such people.
 */
export const peopleTest = test.extend<object, WorkerFixtures>({
  cadenza: [
    async ({}, use) => {
      const people = await startPeopleServer();
      try {
        const { server, owner, seed } = people;
        await use({ server, owner, seed, people, startOver: await startsOver([server], seed) });
      } finally {
        await people.stop();
      }
    },
    { scope: "worker", timeout: 60_000 },
  ],
});

/**
 * The cases with two sources: the Local scenario server as Home, and Mutex
 * (seed-mutex.ts), which the browser has in its list and signs in to with
 * app.signInToMutex().
 */
export const sourcesTest = test.extend<object, WorkerFixtures>({
  cadenza: [
    async ({}, use) => {
      const server = await startServer();
      let mutex: Mutex | undefined;
      try {
        const owner = await signInOwner(server.url);
        const seed = await seedScenario(server.url, owner, server.dir);
        mutex = await startMutex();
        await use({ server, owner, seed, mutex, startOver: await startsOver([server, mutex.server], seed) });
      } finally {
        await mutex?.server.stop();
        await server.stop();
      }
    },
    { scope: "worker", timeout: 60_000 },
  ],
  storageState: async ({ cadenza }, use) =>
    use({
      cookies: [
        {
          name: sessionCookie,
          value: cadenza.mutex!.token,
          domain: "localhost",
          path: "/",
          expires: -1,
          httpOnly: true,
          secure: false,
          sameSite: "Lax",
        },
      ],
      origins: [{ origin: cadenza.server.url, localStorage: mutexInBrowser(cadenza.mutex!) }],
    }),
});

/**
 * A server of its own with nothing on it, for cases that change the server
 * itself: its mode is not locked. It says phones reach it at a home-network
 * address, though it only listens on this computer.
 */
export const bareTest = test.extend<object, WorkerFixtures>({
  cadenza: [
    async ({}, use) => {
      const server = await startServer({ CADENZA_MODE: "", CADENZA_PUBLIC_URL: "http://192.168.1.5:7380" });
      try {
        const owner = await signInOwner(server.url);
        await use({ server, owner, seed: emptySeed, startOver: await startsOver([server], emptySeed) });
      } finally {
        await server.stop();
      }
    },
    { scope: "worker", timeout: 60_000 },
  ],
});

/** A Local server of its own with nothing on it, for cases about the first things someone makes. */
export const emptyTest = test.extend<object, WorkerFixtures>({
  cadenza: [
    async ({}, use) => {
      const server = await startServer();
      try {
        const owner = await signInOwner(server.url);
        await use({ server, owner, seed: emptySeed, startOver: await startsOver([server], emptySeed) });
      } finally {
        await server.stop();
      }
    },
    { scope: "worker", timeout: 60_000 },
  ],
});

type Body = Parameters<typeof test>[2];

/**
 * One case of the test guide. The title starts with the case id; a case whose screens main does not have yet is test.fixme.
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

/** The part of a case that runs which the app doesn't have: listed as fixme, so it isn't taken for covered. */
export function guideGap(id: string, what: string, reason: string): void {
  test.fixme(`${id}, not built: ${what}`, { annotation: [{ type: "gap", description: reason }] }, () => {});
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
