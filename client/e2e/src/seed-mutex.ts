import type { Client } from "@cadenza/app-transport";
import { Machine, type Session } from "./agent.ts";
import { makeCanvas } from "./canvas.ts";
import { signInOwner } from "./owner.ts";
import { exampleData } from "./seed.ts";
import { startServer, type RunningServer } from "./server.ts";

const session: Session = { agent: "claude-code", id: "e2e-build", repo: "infra" };

/** The second source, named Mutex in the browser: a Public server with its own CLI and artifacts. */
export interface Mutex {
  readonly server: RunningServer;
  /** Its id in the browser's list and in addresses: the host and port. */
  readonly id: string;
  readonly client: Client;
  /** Your session there, for the browser's cookie. */
  readonly token: string;
  /** Mutex's "Nightly build is red", which waits for your OK. */
  readonly nightly: string;
  /** Posts one more artifact that needs you there. */
  needsYou(title: string): Promise<string>;
}

/**
 * Starts the second source. It goes by localhost, not 127.0.0.1 as the home
 * server does: cookies ignore ports, so on one name each server's sign-in
 * would replace the other's.
 */
export async function startMutex(): Promise<Mutex> {
  const server = await startServer({ CADENZA_MODE: "public" }, "localhost");
  try {
    const owner = await signInOwner(server.url, server.log());
    const machine = await Machine.pair(server.url, owner, "build-1", server.dir);
    const data = JSON.stringify(await exampleData("incident"));
    const needsYou = async (title: string) => {
      const args = ["post", "--new", "--title", title, "--template", "incident", "--data", data, "--review"];
      return (await machine.json<{ thread: string }>(session, args)).thread;
    };
    const nightly = await needsYou("Nightly build is red");
    await makeCanvas(owner.client, "Hiring plan", "# Hiring plan\n\nTwo engineers by June.");
    return { server, id: new URL(server.url).host, client: owner.client, token: owner.token, nightly, needsYou };
  } catch (e) {
    await server.stop();
    throw e;
  }
}

/** What a browser that added Mutex keeps: it is in the list, not signed in yet. */
export function mutexInBrowser(m: Mutex): { name: string; value: string }[] {
  return [{ name: "cadenza.sources", value: JSON.stringify([{ id: m.id, name: "Mutex", url: m.server.url, addedAt: 1 }]) }];
}
