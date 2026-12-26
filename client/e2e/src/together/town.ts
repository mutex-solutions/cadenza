import { createClient, type Client } from "@cadenza/app-transport";
import type { Browser, BrowserContextOptions } from "@playwright/test";
import { Machine } from "../agent.ts";
import type { Cadenza } from "../fixtures.ts";
import type { Owner } from "../owner.ts";
import { signInOwner } from "../owner.ts";
import { emptySeed } from "../seed.ts";
import { signUpPerson } from "../seed-people.ts";
import { startServer, type OwnServer } from "../server.ts";
import { startSmtpSink, type SmtpSink } from "../smtp-sink.ts";
import { Agent } from "./agent.ts";
import { newDatabase, type DatabaseKind } from "./databases.ts";
import { Device } from "./device.ts";

/** Somebody with an account in a town: their API client, their browsers and their agents. */
export class Person {
  constructor(
    private readonly town: Town,
    readonly handle: string,
    readonly name: string,
    readonly token: string,
    /** Calls the API as an app that shows who wrote what, which today's web app is once row 2.18 is joined. */
    readonly client: Client,
  ) {}

  private get cadenza(): Cadenza {
    return { server: this.town.server, owner: { client: this.client, token: this.token }, seed: emptySeed };
  }

  /** Opens a browser of theirs, with a server that says it can share; it doesn't by itself until the release does. */
  async opens(browser: Browser, look: "laptop" | "phone" = "laptop", more?: BrowserContextOptions): Promise<Device> {
    const device = await this.opensPlain(browser, look, more);
    await device.serverNames("share");
    return device;
  }

  /** The same with the server's own words about what it can do. */
  async opensPlain(browser: Browser, look: "laptop" | "phone" = "laptop", more?: BrowserContextOptions): Promise<Device> {
    const device = await Device.of(browser, this.cadenza, look, this.cadenza.owner, more);
    this.town.closing.push(() => device.context.close());
    return device;
  }

  /** Pairs a computer of theirs and starts an agent session on it. bin is the CLI there: this build's, or an earlier one's. */
  async agent(bin?: string): Promise<Agent> {
    const name = `${this.handle}-${++this.town.computers}`;
    const machine = await Machine.pair(this.town.server.url, this.cadenza.owner, name, this.town.server.dir, bin);
    return new Agent(machine, { agent: "claude-code", id: `together-${name}`, repo: "shop-web" });
  }

  /** Opens an artifact to somebody by name, and they accept. */
  async lets(to: Person, id: string, role: "view" | "edit"): Promise<void> {
    await this.client.call("share-give", { params: { id }, body: { to: `@${to.handle}`, role } });
    await to.client.call("shared-decide", { params: { id }, body: { decision: "once" } });
  }

  /** Their id on an artifact, as its owner's calls name them. */
  async idOn(id: string, owner: Person): Promise<string> {
    const { people } = await owner.client.call("sharing", { params: { id } });
    const found = people.find((p) => p.person?.handle === this.handle)?.person?.id;
    if (!found) throw new Error(`@${this.handle} is not on ${id}`);
    return found;
  }

  /** How the server answers when they read an artifact: their role on it, or the kind of the refusal. */
  async standing(id: string): Promise<string | undefined> {
    return this.client.call("sharing", { params: { id } }).then(
      (s) => s.role,
      (e: { kind?: string }) => e.kind,
    );
  }
}

/** One Public server that Long runs and Mai has an account on, with its emails. */
export interface Town {
  readonly server: OwnServer;
  readonly sink: SmtpSink;
  readonly long: Person;
  readonly mai: Person;
  join(handle: string, name: string): Promise<Person>;
  /** What is closed before the server stops. */
  readonly closing: (() => Promise<void>)[];
  computers: number;
}

const showsAuthors =
  (inner: typeof fetch): typeof fetch =>
  (input, init) => {
    const headers = new Headers(init?.headers);
    headers.set("Cadenza-App-Shows", "authors");
    return inner(input, { ...init, headers });
  };

/** A Public server with open sign-up, run by Long, that sends its emails to sink. */
async function publicServer(sink: SmtpSink, env: Record<string, string> = {}): Promise<{ server: OwnServer; owner: Owner }> {
  const server = await startServer(
    {
      ...env,
      CADENZA_MODE: "",
      CADENZA_SMTP_URL: sink.url,
      CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
      CADENZA_SIGNUP: "open",
      CADENZA_WEB_SOURCES: "off",
    },
    "localhost",
  );
  try {
    const owner = await signInOwner(server.url);
    await owner.client.call("server-mode-set", { body: { mode: "public" } });
    await owner.client.call("people-set", { body: { handle: "long", name: "Long" } });
    return { server, owner };
  } catch (e) {
    await server.stop();
    throw e;
  }
}

/** Starts a town on its own database, runs use, and takes everything down again. */
export async function inTown(
  database: DatabaseKind,
  use: (town: Town) => Promise<void>,
  log: (text: string) => Promise<void>,
): Promise<void> {
  const down: (() => Promise<void>)[] = [];
  const closing: (() => Promise<void>)[] = [];
  try {
    const db = await newDatabase(database);
    down.push(db.drop);
    const sink = await startSmtpSink();
    down.push(sink.stop);
    const { server, owner: setup } = await publicServer(sink, db.env);
    down.push(server.stop);
    const town = { server, sink, closing, computers: 0 } as unknown as { -readonly [K in keyof Town]: Town[K] };
    const person = (handle: string, name: string, token: string) =>
      new Person(town, handle, name, token, createClient({ baseUrl: server.url, token: () => token, fetch: showsAuthors(fetch) }));
    town.join = async (handle, name) =>
      person(handle, name, (await signUpPerson(server.url, sink, handle, { name, email: `${handle}@acme.dev` })).token);
    town.long = person("long", "Long", setup.token);
    town.mai = await town.join("mai", "Mai");
    try {
      await use(town);
    } finally {
      await log(server.log());
      await Promise.all(closing.map((close) => close()));
    }
  } finally {
    for (const stop of down.reverse()) await stop();
  }
}

/** Where pages and copies go: this server itself, or a second one that Long has an account on. */
export interface Host {
  readonly id: string;
  readonly name: string;
  /** Somebody with an account there who isn't Long: Mai here, Khoa elsewhere. */
  readonly reader: Owner;
  readonly server: { readonly url: string };
}

/** A share host: another Public server where Long has an account, and Khoa too. */
export async function shareHost(town: Town): Promise<Host> {
  const { server, owner } = await publicServer(town.sink);
  town.closing.push(server.stop);
  const reader = await signUpPerson(server.url, town.sink, "khoa", { name: "Khoa", email: "khoa@else.example" });
  const { key } = await owner.client.call("host-key-add", { body: { label: "home" } });
  const { id } = await town.long.client.call("share-host-add", { body: { name: "Mutex share", url: server.url, key } });
  return { id, name: "Mutex share", reader, server };
}

export async function hostHere(town: Town): Promise<Host> {
  const { id, name } = await town.long.client.call("share-host-here");
  return { id, name, reader: town.mai, server: town.server };
}
