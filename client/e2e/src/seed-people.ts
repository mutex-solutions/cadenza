import { createClient, type Client } from "@cadenza/app-transport";
import { makeCanvas } from "./canvas.ts";
import type { Owner } from "./owner.ts";
import { signInOwner } from "./owner.ts";
import { emptySeed, type Seeded } from "./seed.ts";
import { startServer, type OwnServer } from "./server.ts";
import { startSmtpSink, type SmtpSink } from "./smtp-sink.ts";

/** Your @name on the Public-mode people server. */
const ownerHandle = "yuki";

/** The people who send you things. */
const people = {
  mai: { name: "Mai Tran", email: "mai@acme.dev" },
  alex: { name: "Alex Le", email: "alex@acme.dev" },
} as const;

/** An account on the people server, signed in. */
export interface Person {
  readonly client: Client;
  /** The web session token the browser holds as its cookie. */
  readonly token: string;
}

/** A Public-mode server with other people on it, and its mail sink. */
export interface PeopleServer {
  readonly server: OwnServer;
  readonly owner: Owner;
  readonly seed: Seeded;
  readonly sink: SmtpSink;
  /**
   * Someone new with an account here, whose email is <handle>@acme.dev. A test that signs people out, blocks them or
   * changes their role does it to one of its own; joining again is another sign-in to the same account.
   */
  join(handle: string, name: string): Promise<Person>;
  /** Somebody new with this email address, who chose no @name yet and never saw the screen that asks for one. */
  arrive(email: string): Promise<Person>;
  stop(): Promise<void>;
}

/**
 * Starts a server for the people cases: set up in Local mode on this
 * computer, switched to Public mode with open sign-up and a mail sink, where
 * Alex Le, someone you have never accepted, sends you "Launch checklist",
 * and Mai Tran, whom you always accept, shares "Onboarding flow v2".
 */
export async function startPeopleServer(): Promise<PeopleServer> {
  const sink = await startSmtpSink();
  // By name, not number: passkeys need a domain.
  const env = {
    CADENZA_MODE: "",
    CADENZA_SMTP_URL: sink.url,
    CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
    CADENZA_SIGNUP: "open",
    // A Public server's own web app shows no other servers (no welcome dialog).
    CADENZA_WEB_SOURCES: "off",
  };
  const server = await startServer(env, "localhost");
  const stop = async () => {
    await server.stop();
    await sink.stop();
  };
  try {
    const owner = await signInOwner(server.url);
    await owner.client.call("server-mode-set", { body: { mode: "public" } });
    await owner.client.call("people-set", { body: { handle: ownerHandle, name: "You" } });
    const { client: alex } = await signUpPerson(server.url, sink, "alex", people.alex);
    const { client: mai } = await signUpPerson(server.url, sink, "mai", people.mai);
    await sendCanvas(alex, "Launch checklist");
    await sendCanvas(mai, "Onboarding flow v2");
    const shared = await owner.client.call("shared", {});
    const fromMai = shared.items.find((it) => it.from.name === people.mai.name);
    if (fromMai) await owner.client.call("shared-decide", { params: { id: fromMai.id }, body: { decision: "always" } });
    const u1 = await makeCanvas(owner.client, "Checkout copy rules", "# Checkout copy rules\n\nSay **Promo code**, never Coupon.");
    const seed: Seeded = { ...emptySeed, own: { u1 } };
    const join = (handle: string, name: string) => signUpPerson(server.url, sink, handle, { name, email: `${handle}@acme.dev` });
    return { server, owner, seed, sink, join, arrive: (email) => signInByCode(server.url, sink, email), stop };
  } catch (e) {
    await stop();
    throw e;
  }
}

/** Signs in by emailed code and takes the handle and the name. */
export async function signUpPerson(url: string, sink: SmtpSink, handle: string, who: { name: string; email: string }): Promise<Person> {
  const person = await signInByCode(url, sink, who.email);
  await person.client.call("people-set", { body: { handle, name: who.name } });
  return person;
}

/**
 * Signs in by emailed code, which makes the account the first time, as a
 * browser does: ask for a code, then send the code the sink caught with the
 * same browser's binding cookie.
 */
export async function signInByCode(url: string, sink: SmtpSink, email: string): Promise<Person> {
  const before = sink.mail.length;
  const asked = await fetch(`${url}/api/v1/auth/email`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ email }),
  });
  if (!asked.ok) throw new Error(`email-link for ${email}: ${asked.status} ${await asked.text()}`);
  const { attempt } = (await asked.json()) as { attempt: string };
  const cookie = asked.headers
    .getSetCookie()
    .map((c) => c.split(";")[0])
    .join("; ");
  const signedIn = await fetch(`${url}/api/v1/auth/email/code`, {
    method: "POST",
    headers: { "content-type": "application/json", cookie },
    body: JSON.stringify({ attempt, code: await sink.codeFor(email, before) }),
  });
  if (!signedIn.ok) throw new Error(`email-code for ${email}: ${signedIn.status} ${await signedIn.text()}`);
  const { token } = (await signedIn.json()) as { token: string };
  return { client: createClient({ baseUrl: url, token: () => token, showsAuthors: "always" }), token };
}

/** Writes a canvas and sends it to you by handle. */
export async function sendCanvas(client: Client, title: string): Promise<void> {
  const id = await makeCanvas(client, title, `# ${title}\n\n- [ ] First step`);
  await client.call("copy-send", { params: { id }, body: { to: `@${ownerHandle}` } });
}
