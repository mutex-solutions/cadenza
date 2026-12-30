/**
 * Everything keys for agents need, with real programs: a server behind HTTPS, a computer with the real CLI, the
 * agent's own Chromium and a site to sign in at. What passes between them is kept, for a search.
 */
import { execFile, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, readdir, readFile, rm } from "node:fs/promises";
import { createServer, request, type IncomingMessage, type Server } from "node:http";
import { createServer as createSecureServer } from "node:https";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";
import { chromium, type Browser, type Page } from "@playwright/test";
import { Machine, type CliResult, type Session } from "./agent.ts";
import { signInOwner, type Owner } from "./owner.ts";
import { startServer, type OwnServer } from "./server.ts";

const portOf = (server: Server) => (server.address() as AddressInfo).port;
const listening = async <S extends Server>(server: S): Promise<S> => {
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  return server;
};
const end = async (server: Server) => {
  server.closeAllConnections();
  await new Promise((done) => server.close(done));
};
const bodyOf = async (message: IncomingMessage) => {
  const parts: Buffer[] = [];
  for await (const part of message) parts.push(part as Buffer);
  return Buffer.concat(parts);
};

/** A certificate for localhost, made for one run. */
async function certificate(dir: string) {
  const [key, cert] = [join(dir, "key.pem"), join(dir, "cert.pem")];
  const name = ["-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost"];
  await promisify(execFile)("openssl", [
    ...["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes", "-days", "2"],
    ...[...name, "-keyout", key, "-out", cert],
  ]);
  return { path: cert, key: await readFile(key), cert: await readFile(cert) };
}

/** HTTPS in front of the server. It hears every request and answer, and can change what the server says about keys. */
async function front(tls: { key: Buffer; cert: Buffer }) {
  const trail: string[] = [];
  const state = { trail, target: "", lie: undefined as ((body: string) => string) | undefined };
  const server = createSecureServer(tls, (req, res) => {
    void (async () => {
      const body = await bodyOf(req);
      trail.push(`${req.method} ${req.url} ${JSON.stringify(req.headers)}`, body.toString("latin1"));
      const { "accept-encoding": _none, ...headers } = req.headers;
      const up = request(state.target + req.url, { method: req.method, headers });
      up.on("error", () => res.destroy());
      res.on("close", () => up.destroy());
      up.on("response", (answer) => {
        trail.push(`${answer.statusCode} ${JSON.stringify(answer.headers)}`);
        const { lie } = state;
        if (lie && req.method === "GET" && req.url?.startsWith("/api/v1/key-requests")) {
          void bodyOf(answer).then((said) => {
            const { "content-length": _length, ...rest } = answer.headers;
            res.writeHead(answer.statusCode ?? 502, rest).end(lie(said.toString()));
          });
          return;
        }
        res.writeHead(answer.statusCode ?? 502, answer.headers);
        // A stream goes on as it comes.
        res.flushHeaders();
        answer.on("data", (part: Buffer) => trail.push(part.toString("latin1")));
        answer.pipe(res);
      });
      up.end(body);
    })();
  });
  await listening(server as unknown as Server);
  return { state, url: `https://localhost:${portOf(server as unknown as Server)}`, stop: () => end(server as unknown as Server) };
}

/** Where the server's pushes to phones go. */
async function relay() {
  const pushes: string[] = [];
  const server = await listening(
    createServer((req, res) => {
      void bodyOf(req).then((body) => {
        pushes.push(body.toString());
        res.writeHead(202).end();
      });
    }),
  );
  return { pushes, url: `http://127.0.0.1:${portOf(server)}`, stop: () => end(server) };
}

const page = (title: string, body: string) =>
  `<!doctype html><html lang="en"><meta charset="utf-8"><title>${title}</title><h1>${title}</h1>${body}</html>`;
const SIGN_IN = `<form method="post" action="/login"><label>User<input name="login" autocomplete="username"></label>
<label>Password<input type="password" name="password"></label><button id="send">Sign in</button></form>`;
const CODE = `<form method="post" action="/code"><label>Code<input name="code" autocomplete="one-time-code"></label><button id="send">Go</button></form>`;

/** A site with a user name, a password and a one-time code. The same pages are at two addresses of this computer. */
async function site() {
  const got: Record<string, string>[] = [];
  const server = await listening(
    createServer((req, res) => {
      void bodyOf(req).then((body) => {
        if (req.method === "POST") got.push(Object.fromEntries(new URLSearchParams(body.toString())));
        res.setHeader("Content-Type", "text/html");
        res.end(req.url === "/login" ? page("One more step", CODE) : req.url === "/code" ? page("Welcome", "") : page("Sign in", SIGN_IN));
      });
    }),
  );
  const port = portOf(server);
  return { got, url: `http://localhost:${port}`, other: `http://127.0.0.1:${port}`, stop: () => end(server) };
}

/** The browser an agent starts and drives itself, with one tab. made: the folder for it, if the command made one. */
async function agentBrowser(made?: string) {
  const profile = made ?? (await mkdtemp(join(tmpdir(), "ck-browser-")));
  const flags = ["--headless", "--no-sandbox", "--no-first-run", "--disable-background-networking", "--disable-sync"];
  const proc = spawn(chromium.executablePath(), [...flags, `--user-data-dir=${profile}`, "--remote-debugging-port=0", "about:blank"], {
    stdio: "ignore",
  });
  const gone = once(proc, "exit");
  let port = "";
  for (let i = 0; !port && i < 400; i++) {
    port = (await readFile(join(profile, "DevToolsActivePort"), "utf8").catch(() => "")).split("\n")[0] ?? "";
    if (!port) await new Promise((r) => setTimeout(r, 25));
  }
  const browser: Browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`);
  const tab: Page = browser.contexts()[0]!.pages()[0]!;
  const stop = async () => {
    await browser.close();
    proc.kill();
    await gone;
  };
  return { port, profile, tab, stop };
}

type AgentBrowser = Awaited<ReturnType<typeof agentBrowser>>;

/** on: whether the server has keys for agents switched on. */
export async function keysWorld(on = true) {
  // Short, for the CLI's sockets have a short limit.
  const dir = await mkdtemp(join(tmpdir(), "ck-"));
  const tls = await certificate(dir);
  const proxy = await front(tls);
  const phones = await relay();
  const place = await site();
  const server: OwnServer = await startServer({
    CADENZA_PUBLIC_URL: proxy.url,
    CADENZA_PUSH_RELAY: phones.url,
    CADENZA_LOG_LEVEL: "debug",
    ...(on ? { CADENZA_AGENT_KEYS: "on" } : {}),
  });
  proxy.state.target = server.url;
  const owner: Owner = await signInOwner(server.url, server.log());
  const config = join(dir, "c");
  const env = { TMPDIR: tmpdir(), SSL_CERT_FILE: tls.path, CADENZA_AGENT_KEYS: "on", CADENZA_OUTPUT: "", CADENZA_CONFIG_DIR: config };
  const machine = await Machine.pair(proxy.url, owner, "Studio", dir, undefined, env);
  /** All a CLI ever printed. */
  const said: string[] = [];
  const browsers: AgentBrowser[] = [];

  const cli = async (session: Session, args: string[], hear?: (text: string) => void): Promise<CliResult> => {
    const result = await machine.run(session, args, hear);
    said.push(result.stdout, result.stderr);
    return result;
  };
  return {
    url: proxy.url,
    proxy: proxy.state,
    pushes: phones.pushes,
    site: place,
    server,
    owner,
    said,
    cli,
    /** Runs a key command that asks. link: where the person answers it. */
    ask(session: Session, args: string[]) {
      let heard = "";
      let tell: (link: string) => void;
      const link = new Promise<string>((done) => (tell = done));
      const result = cli(session, ["key", ...args], (text) => {
        const found = /https:\/\/\S+\/kr_\w+/.exec((heard += text));
        if (found) tell(found[0]);
      });
      const early = result.then((r) => Promise.reject(new Error(`nothing was asked: ${r.stderr}`)));
      early.catch(() => {});
      return { link: Promise.race([link, early]), result };
    },
    /** agent: who has the command make the browser's folder. */
    async browser(url: string, agent?: Session) {
      const made = await agentBrowser(agent && (await cli(agent, ["key", "browser"])).stdout.trim());
      browsers.push(made);
      await made.tab.goto(url);
      return made;
    },
    /** What the server and the CLI keep on disk. Read it once the server has stopped. */
    async files(): Promise<string[]> {
      const all: string[] = [];
      for (const root of [server.dir, config, join(dir, "machines")])
        for (const file of await readdir(root, { recursive: true, withFileTypes: true }))
          if (file.isFile()) all.push((await readFile(join(file.parentPath, file.name))).toString("latin1"));
      return all;
    },
    async stop() {
      for (const b of browsers) {
        await b.stop();
        await rm(b.profile, { recursive: true, force: true, maxRetries: 5 });
      }
      // What still holds a key for a time ends within a second of this.
      await machine.run({ agent: "claude-code", id: "last", repo: "shop" }, ["logout"]);
      await server.stop();
      await Promise.all([proxy.stop(), phones.stop(), place.stop()]);
      await rm(dir, { recursive: true, force: true, maxRetries: 5 });
    },
  };
}

export type KeysWorld = Awaited<ReturnType<typeof keysWorld>>;
