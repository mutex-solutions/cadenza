import { createServer, request, type Server } from "node:http";

/**
 * A proxy that finds every host name on this computer; nothing leaves it. WebKit takes two names under .localhost or .test
 * for unrelated sites and keeps no cookie between them; with this, a test can use names under example.com.
 */
export async function hostNamesHere(): Promise<{ server: string; stop(): Promise<void> }> {
  const proxy: Server = createServer((req, res) => {
    const to = new URL(req.url ?? "/", "http://nowhere.test");
    const on = request(
      { host: "127.0.0.1", port: to.port, path: to.pathname + to.search, method: req.method, headers: req.headers },
      (answer) => {
        res.writeHead(answer.statusCode ?? 502, answer.rawHeaders);
        answer.pipe(res);
      },
    );
    // Nobody listens there: the browser gets no answer either.
    on.on("error", () => res.destroy());
    res.on("close", () => on.destroy());
    req.pipe(on);
  });
  await new Promise<void>((r) => proxy.listen(0, "127.0.0.1", r));
  const at = proxy.address();
  if (!at || typeof at !== "object") throw new Error("the proxy has no port");
  return {
    server: `http://127.0.0.1:${at.port}`,
    stop: async () => {
      proxy.closeAllConnections();
      await new Promise((r) => proxy.close(r));
    },
  };
}
