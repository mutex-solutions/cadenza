import { test as base, expect } from "@playwright/test";
import { Machine } from "../agent.ts";
import type { Cadenza } from "../fixtures.ts";
import { signInOwner } from "../owner.ts";
import { emptySeed } from "../seed.ts";
import { startServer, type OwnServer } from "../server.ts";
import { Agent } from "./agent.ts";
import { newDatabase, type DatabaseKind } from "./databases.ts";
import { Device } from "./device.ts";

export interface TogetherOptions {
  database: DatabaseKind;
}

/** One case's own server: it may be stopped, killed and started again. */
interface OwnCadenza extends Cadenza {
  readonly server: OwnServer;
}

interface Fixtures {
  cadenza: OwnCadenza;
  /** Two agents of different kinds, each on its own paired computer. */
  claude: Agent;
  codex: Agent;
  /** Two browsers of the owner, each signed in for itself. */
  laptop: Device;
  phone: Device;
}

export const test = base.extend<Fixtures & TogetherOptions>({
  database: ["sqlite", { option: true }],
  cadenza: async ({ database }, use, info) => {
    const db = await newDatabase(database);
    try {
      const server = await startServer(db.env);
      try {
        await use({ server, owner: await signInOwner(server.url, server.log()), seed: emptySeed });
      } finally {
        if (info.status !== info.expectedStatus) await info.attach("server.log", { body: server.log() });
        await server.stop();
      }
    } finally {
      await db.drop();
    }
  },
  claude: async ({ cadenza }, use) => {
    const { server, owner } = cadenza;
    const machine = await Machine.pair(server.url, owner, "vm0", server.dir);
    await use(new Agent(machine, { agent: "claude-code", id: "together-claude", repo: "shop-web" }));
  },
  codex: async ({ cadenza }, use) => {
    const { server, owner } = cadenza;
    const machine = await Machine.pair(server.url, owner, "macbook", server.dir);
    await use(new Agent(machine, { agent: "codex", id: "together-codex", repo: "payments-api" }));
  },
  laptop: async ({ browser, cadenza }, use) => {
    const device = await Device.open(browser, cadenza, "laptop");
    await use(device);
    await device.context.close();
  },
  phone: async ({ browser, cadenza }, use) => {
    const device = await Device.open(browser, cadenza, "phone");
    await use(device);
    await device.context.close();
  },
});

export { expect };
