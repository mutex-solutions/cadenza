import { spawn, type ChildProcess } from "node:child_process";
import { mkdtemp, readFile, rm, stat } from "node:fs/promises";
import { createServer as createHttpServer, type Server as HttpServer } from "node:http";
import { createServer, type Server, type Socket } from "node:net";
import { extname, join, normalize } from "node:path";
import { repoRoot, scratchDir, serverBin } from "./paths.ts";
import { freePort, waitHealthy } from "./server.ts";

/**
 * The hosted shape (split) on this computer: a real cadenza-server
 * in Public mode as the API on one host, the built web app on another host
 * under the same parent (http://api.cadenza.localhost:<port> and
 * http://app.cadenza.localhost:<port>; Chromium resolves *.localhost to this
 * computer), and a mail server that keeps what the API sends. Cross origin,
 * same site, host-only cookies, without TLS.
 */
export interface SplitStack {
  /** The API's address as browsers use it (CADENZA_PUBLIC_URL). */
  readonly api: string;
  /** The same server for node and the CLI, by address (no name lookup). */
  readonly apiLocal: string;
  /** The web app's address (CADENZA_WEB_URL). */
  readonly web: string;
  readonly dir: string;
  readonly mail: MailSink;
  log(): string;
  /** Stops the API while during runs, then starts it again with the same data. The web app's host stays. */
  outage(during: () => Promise<void>): Promise<void>;
  stop(): Promise<void>;
}

const webDist = join(repoRoot, "client", "apps", "web", "dist");

/** hosts are the two names; other than *.localhost, the browser must be told where they are (--host-resolver-rules). */
export async function startSplit(hosts = { api: "api.cadenza.localhost", web: "app.cadenza.localhost" }): Promise<SplitStack> {
  const dir = await mkdtemp(join(scratchDir, "split-"));
  const [apiPort, webPort] = [await freePort(), await freePort()];
  const api = `http://${hosts.api}:${apiPort}`;
  const web = `http://${hosts.web}:${webPort}`;
  const apiLocal = `http://127.0.0.1:${apiPort}`;
  const mail = await startMailSink();
  const output: string[] = [];
  const log = () => output.join("");
  const start = async () => {
    const proc = spawn(serverBin(), ["serve"], {
      env: {
        ...process.env,
        CADENZA_ADDR: `127.0.0.1:${apiPort}`,
        CADENZA_PUBLIC_URL: api,
        CADENZA_WEB_URL: web,
        CADENZA_MODE: "public",
        CADENZA_DATA_DIR: join(dir, "data"),
        CADENZA_DATABASE: `sqlite:${join(dir, "data", "cadenza.db")}`,
        CADENZA_SMTP_URL: `smtp://127.0.0.1:${mail.port}`,
        CADENZA_SMTP_FROM: "Cadenza <cadenza@cadenza.localhost>",
        CADENZA_LOG_LEVEL: "warn",
      },
      stdio: ["ignore", "pipe", "pipe"],
    });
    proc.stdout?.on("data", (b: Buffer) => output.push(b.toString()));
    proc.stderr?.on("data", (b: Buffer) => output.push(b.toString()));
    try {
      await waitHealthy(apiLocal, proc);
    } catch (e) {
      proc.kill("SIGKILL");
      throw new Error(`cadenza-server did not start: ${(e as Error).message}\n${log()}`, { cause: e });
    }
    return proc;
  };
  const site = await serveWebApp(webPort, api);
  let proc = await start().catch((e: unknown) => {
    site.close();
    mail.close();
    throw e;
  });
  const outage = async (during: () => Promise<void>) => {
    await stopProcess(proc);
    try {
      await during();
    } finally {
      proc = await start();
    }
  };
  const stop = async () => {
    await stopProcess(proc);
    await new Promise((r) => site.close(r));
    mail.close();
    await rm(dir, { recursive: true, force: true });
  };
  return { api, apiLocal, web, dir, mail, log, outage, stop };
}

/**
 * The web app's own host, as the cadenza-web image serves it: the built
 * files, /config.js naming the API, index.html for every other path, and
 * the server's content security policy with the API's origin added.
 */
async function serveWebApp(port: number, api: string): Promise<HttpServer> {
  const index = await readFile(join(webDist, "index.html")).catch(() => {
    throw new Error(`${webDist} has no index.html: build the web app first (make web)`);
  });
  const csp =
    "default-src 'self'; script-src 'self' 'sha256-DmBNs4/SnOvKzJ1yfhJb1LVMFTEIaE/7LdnMLyqvHHM='; style-src 'self' 'unsafe-inline'; " +
    `img-src 'self' data: blob: ${api}; media-src 'self' blob: ${api}; connect-src 'self' ${api}; ` +
    "frame-src 'self' blob: data:; worker-src 'self' blob:; font-src 'self' data:; object-src 'none'; base-uri 'none'; " +
    "frame-ancestors 'none'; form-action 'self'";
  const config = `window.cadenzaConfig = { apiUrl: ${JSON.stringify(api)} };\n`;
  const srv = createHttpServer((req, res) => {
    void (async () => {
      const path = normalize(decodeURIComponent(new URL(req.url ?? "/", "http://x").pathname));
      res.setHeader("Content-Security-Policy", csp);
      res.setHeader("X-Content-Type-Options", "nosniff");
      res.setHeader("Referrer-Policy", "no-referrer");
      if (path === "/page-frame.html") {
        // An artifact's web page is written into this file; it alone runs inline scripts.
        res.setHeader(
          "Content-Security-Policy",
          "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; " +
            "font-src data:; sandbox allow-scripts; frame-ancestors 'self'",
        );
      }
      if (path === "/config.js") {
        res.writeHead(200, { "Content-Type": "text/javascript", "Cache-Control": "no-cache" });
        res.end(config);
        return;
      }
      const file = join(webDist, path);
      if (file.startsWith(webDist + "/") && path !== "/index.html" && (await stat(file).catch(() => null))?.isFile()) {
        res.writeHead(200, { "Content-Type": types[extname(file)] ?? "application/octet-stream" });
        res.end(await readFile(file));
        return;
      }
      if (path.startsWith("/assets/") || (extname(path) !== "" && path !== "/index.html")) {
        res.writeHead(404).end();
        return;
      }
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-cache" });
      res.end(index);
    })().catch(() => res.writeHead(500).end());
  });
  await new Promise<void>((r) => srv.listen(port, "127.0.0.1", r));
  return srv;
}

const types: Record<string, string> = {
  ".js": "text/javascript",
  ".css": "text/css",
  ".html": "text/html; charset=utf-8",
  ".json": "application/json",
  ".webmanifest": "application/manifest+json",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".wasm": "application/wasm",
  ".woff2": "font/woff2",
};

/** A mail server on this computer that keeps every message's text. */
interface MailSink {
  readonly port: number;
  /** Waits for the next message to an address whose text has a link to path, and returns that link. */
  link(to: string, path: string): Promise<string>;
  close(): void;
}

interface Mail {
  to: string[];
  text: string;
}

async function startMailSink(): Promise<MailSink & { close(): void }> {
  const mails: Mail[] = [];
  const waiters = new Set<() => void>();
  const sockets = new Set<Socket>();
  const srv: Server = createServer((sock) => {
    sockets.add(sock);
    sock.on("close", () => sockets.delete(sock));
    let buf = "";
    let inData = false;
    let to: string[] = [];
    sock.write("220 cadenza.localhost test mail\r\n");
    sock.on("data", (b: Buffer) => {
      buf += b.toString("utf8");
      for (;;) {
        if (inData) {
          const end = buf.indexOf("\r\n.\r\n");
          if (end < 0) return;
          const raw = buf.slice(0, end);
          buf = buf.slice(end + 5);
          inData = false;
          mails.push({ to, text: decodeMail(raw) });
          to = [];
          sock.write("250 kept\r\n");
          for (const w of waiters) w();
          continue;
        }
        const nl = buf.indexOf("\r\n");
        if (nl < 0) return;
        const line = buf.slice(0, nl);
        buf = buf.slice(nl + 2);
        const verb = line.slice(0, 4).toUpperCase();
        if (verb === "EHLO" || verb === "HELO") sock.write("250 cadenza.localhost\r\n");
        else if (verb === "RCPT") {
          to.push(/<([^>]*)>/.exec(line)?.[1]?.toLowerCase() ?? "");
          sock.write("250 ok\r\n");
        } else if (verb === "DATA") {
          inData = true;
          sock.write("354 go on\r\n");
        } else if (verb === "QUIT") {
          sock.end("221 bye\r\n");
          return;
        } else sock.write("250 ok\r\n");
      }
    });
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  const addr = srv.address();
  if (!addr || typeof addr !== "object") throw new Error("the mail server has no port");
  let seen = 0;
  const find = (to: string, path: string): string | undefined => {
    for (let i = seen; i < mails.length; i++) {
      const m = mails[i]!;
      const link = new RegExp(`https?://\\S*${path.replace(/[/.]/g, "\\$&")}#\\S+`).exec(m.text)?.[0];
      if (m.to.includes(to.toLowerCase()) && link) {
        seen = i + 1;
        return link;
      }
    }
    return undefined;
  };
  return {
    port: addr.port,
    link: (to, path) =>
      new Promise((resolve) => {
        const check = () => {
          const l = find(to, path);
          if (l) {
            waiters.delete(check);
            resolve(l);
          }
        };
        waiters.add(check);
        check();
      }),
    close: () => {
      for (const s of sockets) s.destroy();
      srv.close();
    },
  };
}

/** The body of a quoted-printable message, without its headers. */
function decodeMail(raw: string): string {
  const body = raw.slice(raw.indexOf("\r\n\r\n") + 4).replace(/^\.\./gm, ".");
  const bytes = body.replace(/=\r\n/g, "").replace(/=([0-9A-F]{2})/g, (_, h: string) => String.fromCharCode(parseInt(h, 16)));
  return Buffer.from(bytes, "latin1").toString("utf8");
}

async function stopProcess(proc: ChildProcess): Promise<void> {
  if (proc.exitCode !== null) return;
  const exited = new Promise((r) => proc.once("exit", r));
  proc.kill("SIGTERM");
  await exited;
}
