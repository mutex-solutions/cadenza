// Exercise the catalog wire format without React Native.
import { expect, it, vi } from "vitest";
import { createClient, type Client } from "@cadenza/app-transport";
import { pageFields, pageData } from "./pageFields";

it("presents structured slots as rows and fetches a repeated custom block once", async () => {
  const slots = ["links", "metrics", "choices", "checklist", "weekly", "weekly"].map((block, i) => ({ name: "s" + i, block }));
  const fields = [{ name: "date", type: "date" }];
  const call = vi.fn(async (_name: string, { params }: { params: { name: string } }) => ({
    definition: params.name === "weekly" ? { fields } : { slots },
  }));
  const form = await pageFields({ call } as unknown as Client, {
    name: "brief",
    kind: "template",
    source: "agent",
    version: 1,
    group: "yours",
    use_for: "Today",
  });
  expect(call).toHaveBeenCalledTimes(2);
  expect(form.map((f) => f.type)).toEqual(["list", "list", "list", "list", "group", "group"]);
  expect(
    pageData(form, {
      s0: [{ title: "Docs", url: "https://example.org" }],
      s1: [{ label: "Sales", value: "0" }],
      s2: [{ title: "A", pros: "First\nSecond" }],
      s3: [{ text: "Done", done: "yes" }],
      s4: [{ date: "2026-01-03" }],
    }),
  ).toEqual({
    s0: [{ title: "Docs", url: "https://example.org" }],
    s1: [{ label: "Sales", value: 0 }],
    s2: [{ title: "A", pros: ["First", "Second"] }],
    s3: [{ text: "Done", done: true }],
    s4: { date: "2026-01-03" },
  });
});

it("draws a chart from cells and says what is wrong with them", () => {
  const field = [{ name: "sales", label: "Sales", type: "chart" }];
  const cells = (sum: string) => ({
    sales: {
      mark: "bar",
      grid: [
        ["Month", "Sum"],
        ["May", sum],
      ],
    },
  });
  expect(pageData(field, cells("9"))).toMatchObject({ sales: { data: { values: [{ label: "May", value: 9 }] } } });
  expect(() => pageData(field, cells("many"))).toThrow("Sales: “many” in Sum is not a number.");
  expect(pageData(field, { sales: { mark: "bar", grid: [["", ""]] } })).toEqual({});
});
it("asks for the fields of the block version the template keeps", async () => {
  const call = vi.fn(async (_name: string, { params }: { params: { name: string }; query?: { version: number } }) =>
    params.name === "card"
      ? {
          definition: { fields: [{ name: "who", type: "text" }] },
          versions: [{ version: 1, definition: { fields: [{ name: "day", type: "text" }] } }],
        }
      : { definition: { slots: [{ name: "one", block: "card" }] }, blocks: [{ name: "card", version: 1, in_use: 2 }] },
  );
  const entry = { name: "report", kind: "template", source: "agent", version: 1, group: "yours", use_for: "Today" };
  const form = await pageFields({ call } as unknown as Client, entry);
  expect(call.mock.calls[1]?.[1].query).toEqual({ version: 1 });
  expect(form[0]?.fields?.map((f) => f.name)).toEqual(["day"]);
});

it("sends a number with every digit that was typed", async () => {
  let sent = "";
  const fetch = (async (_: unknown, init: RequestInit) => {
    sent = init.body as string;
    return new Response("{}");
  }) as typeof globalThis.fetch;
  const typed = (value: string) => pageData([{ name: "n", type: "number" }], { n: value });
  const send = (value: string) =>
    createClient({ fetch, csrf: () => "value" }).call("page-preview", { body: { template: "t", data: typed(value) } });
  for (const n of ["12345678901234567890", "0.12345678901234567891", "12", "-0.5"]) {
    await send(n);
    expect(sent).toContain(`"data":{"n":${n}}`);
  }
  for (const bad of ["1e400", "x"]) expect(() => typed(bad)).toThrow("Enter a number for n.");
});
