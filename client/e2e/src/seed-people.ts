import { createClient, type Client } from "@cadenza/app-transport";
import type { Owner } from "./owner.ts";
import { signInOwner } from "./owner.ts";
import type { Seeded } from "./seed.ts";
import { startServer, type RunningServer } from "./server.ts";
import { startSmtpSink, type SmtpSink } from "./smtp-sink.ts";

/** Your handle on the Public-mode people server. */
const ownerHandle = "you";

/** The mock's people (design/app-web.html): who sends you things. */
const people = {
  mai: { name: "Mai Tran", email: "mai@acme.dev" },
  alex: { name: "Alex Le", email: "alex@acme.dev" },
} as const;

/** A Public-mode server with other people on it, and its mail sink. */
export interface PeopleServer {
  readonly server: RunningServer;
  readonly owner: Owner;
  readonly seed: Seeded;
  readonly sink: SmtpSink;
  stop(): Promise<void>;
}

/**
 * Starts a server for the people cases (#94): set up in Local mode on this
 * computer, switched to Public mode with open sign-up and a mail sink, where
 * Alex Le, someone you have never accepted, sends you "Launch checklist",
 * and Mai Tran, whom you always accept, shares "Onboarding flow v2".
 */
export async function startPeopleServer(): Promise<PeopleServer> {
  const sink = await startSmtpSink();
  const server = await startServer({
    CADENZA_MODE: "",
    CADENZA_SMTP_URL: sink.url,
    CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
    CADENZA_SIGNUP: "open",
    // A Public server's own web app shows no other servers (no welcome dialog).
    CADENZA_WEB_SOURCES: "off",
  });
  const stop = async () => {
    await server.stop();
    await sink.stop();
  };
  try {
    const owner = await signInOwner(server.url);
    await owner.client.call("server-mode-set", { body: { mode: "public" } });
    await owner.client.call("people-set", { body: { handle: ownerHandle, name: "You" } });
    const alex = await signUp(server.url, sink, "alex", people.alex);
    const mai = await signUp(server.url, sink, "mai", people.mai);
    await sendCanvas(alex, "Launch checklist");
    await sendCanvas(mai, "Onboarding flow v2");
    const shared = await owner.client.call("shared", {});
    const fromMai = shared.items.find((it) => it.from.name === people.mai.name);
    if (fromMai) await owner.client.call("shared-decide", { params: { id: fromMai.id }, body: { decision: "always" } });
    const seed: Seeded = {
      machines: {} as Seeded["machines"],
      ids: {},
      questions: {},
      own: {},
      post: () => Promise.reject(new Error("the people server has no agent sessions")),
    };
    return { server, owner, seed, sink, stop };
  } catch (e) {
    await stop();
    throw e;
  }
}

/**
 * Makes an account through open sign-up, as a browser does: ask for a code,
 * then send the code the sink caught with the same browser's binding cookie.
 */
async function signUp(url: string, sink: SmtpSink, handle: string, who: { name: string; email: string }): Promise<Client> {
  return (await signUpPerson(url, sink, handle, who)).client;
}

/** signUp, with the web session token the browser holds as its cookie. */
export async function signUpPerson(
  url: string,
  sink: SmtpSink,
  handle: string,
  who: { name: string; email: string },
): Promise<{ client: Client; token: string }> {
  const asked = await fetch(`${url}/api/v1/auth/email`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ email: who.email }),
  });
  if (!asked.ok) throw new Error(`email-link for ${who.email}: ${asked.status} ${await asked.text()}`);
  const { attempt } = (await asked.json()) as { attempt: string };
  const cookie = asked.headers
    .getSetCookie()
    .map((c) => c.split(";")[0])
    .join("; ");
  const signedIn = await fetch(`${url}/api/v1/auth/email/code`, {
    method: "POST",
    headers: { "content-type": "application/json", cookie },
    body: JSON.stringify({ attempt, code: await sink.codeFor(who.email) }),
  });
  if (!signedIn.ok) throw new Error(`email-code for ${who.email}: ${signedIn.status} ${await signedIn.text()}`);
  const { token } = (await signedIn.json()) as { token: string };
  const client = createClient({ baseUrl: url, token: () => token });
  await client.call("people-set", { body: { handle, name: who.name } });
  return { client, token };
}

/** Writes a canvas and sends it to you by handle. */
async function sendCanvas(client: Client, title: string): Promise<void> {
  const draft = await client.call("draft-save", { body: { title, body: `# ${title}\n\n- [ ] First step` } });
  const made = await client.call("draft-publish", { params: { id: draft.id } });
  await client.call("copy-send", { params: { id: made.artifact_id }, body: { to: `@${ownerHandle}` } });
}
