import { request } from "node:http";
import type { AddressInfo } from "node:net";
import { afterEach, expect, it, vi } from "vitest";
import { serve } from "../src/dev.ts";
import relay from "../package.json" with { type: "json" };

afterEach(() => vi.unstubAllEnvs());

it("answers on this computer only, and stops reading a body over the limit", async () => {
  vi.stubEnv("RELAY_FAKE_UPSTREAM", "1");
  const server = await serve(0);
  try {
    const { address, port } = server.address() as AddressInfo;
    expect(address).toBe("127.0.0.1");
    const status = await new Promise<number | undefined>((answered, failed) => {
      const req = request({ host: address, port, path: "/v1/push", method: "POST" }, (res) => {
        res.resume();
        answered(res.statusCode);
        // The body never ends: only a relay that reads all of it would wait.
        req.destroy();
      });
      req.on("error", failed);
      req.write(Buffer.alloc(64 * 1024));
    });
    expect(status).toBe(413);
  } finally {
    server.closeAllConnections();
    server.close();
  }
});

// dev.ts starts by import.meta.main, which Node has since 24.2: an older one would end without a word.
it("asks for a Node that can start it", () => {
  const [major = 0, minor = 0] = (/^>=(\d+)\.(\d+)$/.exec(relay.engines.node) ?? []).slice(1).map(Number);
  expect(major * 1000 + minor).toBeGreaterThanOrEqual(24_002);
});
