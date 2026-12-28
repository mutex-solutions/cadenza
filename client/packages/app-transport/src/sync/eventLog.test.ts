import { describe, expect, it } from "vitest";
import type { EventList } from "../api.gen.ts";
import { createClient } from "../everyCall.ts";
import { fakeFetch } from "../test/fakes.ts";
import { newestChange, readChanges } from "./eventLog.ts";
import { ev } from "./test/fakeEventSource.ts";

const full = (from: number) => Array.from({ length: 500 }, (_, i) => ev(from + i, "post.added"));

describe("newestChange", () => {
  it("asks once for the latest cursor instead of transferring 10,000 changes", async () => {
    const f = fakeFetch({
      "GET /api/v1/events": ({ url }) => {
        const query = new URL(url, "http://x").searchParams;
        const after = Number(query.get("after"));
        const events = query.has("latest") || after === 10_000 ? [] : full(after + 1);
        return { body: { events, last: events.at(-1)?.seq ?? 10_000 } };
      },
    });
    expect(await newestChange(createClient({ fetch: f.fetch }))).toBe(10_000);
    expect(f.calls).toHaveLength(1);
  });

  it("reads full pages until a short one", async () => {
    const pages: Record<string, EventList> = {
      "0": { events: full(1), last: 500 },
      "500": { events: [ev(501, "x")], last: 501 },
    };
    const f = fakeFetch({ "GET /api/v1/events": (c) => ({ body: pages[new URL(c.url, "http://x").searchParams.get("after")!] }) });
    expect(await newestChange(createClient({ fetch: f.fetch }))).toBe(501);
    expect(f.calls).toHaveLength(2);
  });
});

describe("readChanges", () => {
  it("hands over each page after the moving cursor", async () => {
    let cursor = 10;
    const f = fakeFetch({
      "GET /api/v1/events": (c) => {
        const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
        return { body: after === 10 ? { events: full(11), last: 510 } : { events: [ev(511, "x")], last: 511 } };
      },
    });
    const seen: number[] = [];
    const outcome = await readChanges(
      createClient({ fetch: f.fetch }),
      () => cursor,
      (events, last) => {
        seen.push(events.length);
        cursor = last;
      },
    );
    expect(outcome).toBe("done");
    expect(seen).toEqual([500, 1]);
  });

  it("reports a reset without handing anything over", async () => {
    const f = fakeFetch({ "GET /api/v1/events": () => ({ body: { events: [], last: 0, reset: true } }) });
    const pages: unknown[] = [];
    expect(
      await readChanges(
        createClient({ fetch: f.fetch }),
        () => 3,
        (e) => pages.push(e),
      ),
    ).toBe("reset");
    expect(pages).toEqual([]);
  });
});
