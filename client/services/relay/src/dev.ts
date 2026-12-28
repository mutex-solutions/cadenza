// Runs the relay locally under Node, with the same code as the Worker:
//
//   node src/dev.ts                         # PORT=8787, a fresh HANDLE_KEY
//   RELAY_FAKE_UPSTREAM=1 node src/dev.ts   # record pushes instead of calling Apple and Google
//
// Only this computer reaches it. With the fake upstream, GET /_dev/delivered lists what would have gone out.
// Real credentials come from the same variables as the Worker's (index.ts Env).
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import { encode } from "./b64.ts";
import { depsFrom, type Env } from "./index.ts";
import { memoryLimiter } from "./limits.ts";
import { MAX_BODY } from "./push.ts";
import { handle, type Deps } from "./relay.ts";
import type { Delivery } from "./upstream.ts";

const delivered: Delivery[] = [];

async function devDeps(): Promise<Deps> {
  const env = { ...process.env } as unknown as Env;
  env.HANDLE_KEY ||= encode(crypto.getRandomValues(new Uint8Array(32)));
  env.PUSH_LIMIT = memoryLimiter(120, 60_000, Date.now);
  env.SERVER_LIMIT = memoryLimiter(6000, 60_000, Date.now);
  env.HANDLE_LIMIT = memoryLimiter(30, 60_000, Date.now);
  const d = await depsFrom(env);
  if (process.env.RELAY_FAKE_UPSTREAM === "1") {
    const record = (x: Delivery) => (delivered.push(x), Promise.resolve("sent" as const));
    d.send = { fcm: record, apns: record };
  }
  return d;
}

async function toRequest(req: IncomingMessage): Promise<Request> {
  const chunks: Buffer[] = [];
  let size = 0;
  // A little over the limit is enough for the relay to refuse it.
  for await (const c of req.iterator({ destroyOnReturn: false })) {
    chunks.push(c as Buffer);
    size += (c as Buffer).length;
    if (size > MAX_BODY) break;
  }
  const headers = new Headers();
  for (const [k, v] of Object.entries(req.headers)) if (typeof v === "string") headers.set(k, v);
  const body = req.method === "GET" || req.method === "HEAD" ? null : Buffer.concat(chunks);
  return new Request(`http://localhost${req.url ?? "/"}`, { method: req.method ?? "GET", headers, body });
}

/** Runs the relay on this computer's own address; port 0 is any free one. */
export async function serve(port: number): Promise<Server> {
  const deps = await devDeps();
  const server = createServer((req: IncomingMessage, res: ServerResponse) => {
    void (async () => {
      if (req.url === "/_dev/delivered" && process.env.RELAY_FAKE_UPSTREAM === "1") {
        res.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify(delivered));
        return;
      }
      const out = await handle(await toRequest(req), deps);
      res.writeHead(out.status, Object.fromEntries(out.headers)).end(Buffer.from(await out.arrayBuffer()));
    })().catch((err: unknown) => {
      console.error(err);
      res.writeHead(500).end();
    });
  });
  await new Promise<void>((up) => server.listen(port, "127.0.0.1", up));
  return server;
}

if (import.meta.main) {
  const port = Number(process.env.PORT ?? 8787);
  await serve(port);
  console.log(`push relay on http://localhost:${port}`);
}
