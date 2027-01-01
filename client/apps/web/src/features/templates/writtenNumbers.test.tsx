import { useState } from "react";
import { expect, it } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { createClient, readJson } from "@cadenza/app-transport";
import type { PostView } from "@cadenza/app-transport/api";
import { words } from "../../app/unsentStore.ts";
import { HOME } from "../../app/unsentWords.ts";
import { FieldInput } from "./FieldInput.tsx";
import { asLines, asText, dataFor, valuesFor, type Field, type Values } from "./fields.ts";
import { keptForm } from "./keptForm.ts";
import type { Kept } from "./keptPlace.ts";
import { dataOf, partsOf } from "./refill.ts";
import { editPage, post, saves, threadOf } from "./test/forms.tsx";

const N = "12345678901234567890";

/** What the server is sent for a part whose form was opened, and changed or not. */
async function changed(field: Field, block: string, value: string, change?: () => void): Promise<string> {
  let sent = "";
  const answer = `{"posts":[{"attachments":[{"template":"x","data":{"slots":[{"name":"value","block":"${block}","value":${value}}]}}]}]}`;
  const fetch = (async (_: unknown, init: RequestInit) => {
    if (init.method !== "GET") sent = init.body as string;
    return new Response(init.method === "GET" ? answer : "{}");
  }) as typeof globalThis.fetch;
  const client = createClient({ fetch, csrf: () => "value" });
  const { posts } = (await client.call("thread-view", { params: { id: "t_1" } })) as unknown as { posts: PostView[] };
  const data = dataOf(partsOf(posts[0]!)[0]!);
  const f = asText(field, data);
  let now: Values = valuesFor([f], { value: data });
  function Form() {
    const [v, set] = useState(now.value);
    return <FieldInput field={f} value={v} busy={() => undefined} change={(next) => set((now = { value: next }).value)} />;
  }
  const { unmount } = render(<Form />);
  change?.();
  shown = screen.queryAllByRole<HTMLInputElement>("textbox").map((el) => el.value);
  unmount();
  text = asLines([f], now);
  await client.call("page-preview", { body: { template: "t", data: dataFor([f], now) } });
  return sent;
}
let shown: string[];
let text: string;

it("a table keeps a long number while another cell is changed", async () => {
  const field = { name: "value", type: "table" };
  const type = () => fireEvent.change(screen.getByDisplayValue("An"), { target: { value: "Bo" } });
  const sent = await changed(field, "table", `{"columns":["Id","Name"],"rows":[[${N},"An"]]}`, type);
  expect(sent).toContain(`"rows":[[${N},"Bo"]]`);
  expect(shown).toContain(N);
  expect(text).toBe(`Value:\nId\tName\n${N}\tBo`);
});

it("key numbers keep a long number while the label is changed", async () => {
  const field = {
    name: "value",
    type: "list",
    fields: [
      { name: "label", type: "text" },
      { name: "value", type: "figure" },
    ],
  };
  const type = () => fireEvent.change(screen.getByDisplayValue("Id"), { target: { value: "Account" } });
  expect(await changed(field, "metrics", `[{"label":"Id","value":${N}}]`, type)).toContain(`{"label":"Account","value":${N}}`);
  expect(shown).toEqual(["Account", N]);
  expect(text).toBe(`Label: Account\nValue: ${N}`);
});

it("a chart that is changed as text shows and keeps its long numbers", async () => {
  const chart = `{"mark":"rule","data":{"values":[{"id":${N}}]}}`;
  expect(await changed({ name: "value", type: "chart" }, "chart", chart)).toContain(chart);
  expect(shown).toEqual([chart]);
});

it("a chart made of cells keeps a long amount, also one that is typed", async () => {
  const made = (n: string) =>
    `{"mark":{"type":"bar","tooltip":true},"data":{"values":[{"label":"a","value":${n}}]},"encoding":{"x":{"field":"label","type":"nominal","sort":null,"title":"Name"},"y":{"field":"value","type":"quantitative","title":"N"}}}`;
  const field = { name: "value", type: "chart" };
  expect(await changed(field, "chart", made(N))).toContain(made(N));
  expect(shown).toContain(N);
  const type = () => fireEvent.change(screen.getByDisplayValue("5"), { target: { value: N } });
  expect(await changed(field, "chart", made("5"), type)).toContain(made(N));
});

it("a field for a number shows a long one and keeps every digit that is typed", async () => {
  const field = { name: "value", type: "number" };
  await changed(field, "x", "1");
  let now: unknown;
  render(<FieldInput field={field} value={undefined} busy={() => undefined} change={(v) => (now = v)} />);
  const input = document.querySelector("input")!;
  fireEvent.change(input, { target: { value: N } });
  render(<FieldInput field={field} value={now} busy={() => undefined} change={() => undefined} />);
  expect(document.querySelectorAll("input")[1]!.value).toBe(N);
  fireEvent.change(input, { target: { value: "2.50" } });
  expect(now).toBe(2.5);
});

it("a kept form keeps every digit, and a tab with an earlier version of the app reads the numbers it always did", () => {
  localStorage.clear();
  const field = { name: "value", type: "table" };
  const text = `{"columns":["Id"],"rows":[[${N}],[-0.0],[5],["${N}"]]}`;
  const [exact, plain] = [readJson, JSON.parse].map((read) => {
    const data = read(text) as unknown;
    return { values: valuesFor([field], { value: data }), was: JSON.stringify(data) };
  });
  const form = keptForm(HOME, "page/block/week-card");
  form.keep(exact!);
  expect(keptForm(HOME, "page/block/week-card").read([field])).toEqual(exact);
  // How the earlier version reads it: the values and the part as it stood, which it compares with the page's.
  const old = JSON.parse(words.read(HOME, "form", "page/block/week-card")!) as Kept;
  expect(JSON.stringify([old.values, old.was])).toBe(JSON.stringify([plain!.values, plain!.was]));
  // What that version keeps again has no digits to give back.
  form.keep({ values: old.values, was: old.was });
  expect(keptForm(HOME, "page/block/week-card").read([field])?.was).toBe(plain!.was);
});

it("a form that an earlier version of the app kept isn't taken for one of a part that changed", async () => {
  localStorage.clear();
  const value = readJson(`{"columns":["Id","Name"],"rows":[[${N},"An"]]}`);
  const page = post("plan", [{ name: "list", label: "List", block: "table", value }]);
  const open = async () => {
    const page1 = editPage(page, { ...saves, ...threadOf(page) });
    fireEvent.click(await screen.findByRole("button", { name: "Edit List" }, { timeout: 3000 }));
    return page1;
  };
  const first = await open();
  fireEvent.change(await screen.findByDisplayValue("An"), { target: { value: "Bo" } });
  first.unmount();
  const key = Object.keys(localStorage).find((name) => name.includes("/form/"))!;
  const { wasExact, ...form } = JSON.parse(localStorage.getItem(key)!) as Record<string, unknown>;
  expect(wasExact).toContain(N);
  localStorage.setItem(key, JSON.stringify(form));
  await open();
  expect(await screen.findByDisplayValue("Bo")).toBeTruthy();
  expect(screen.getByText<HTMLButtonElement>("Save version").disabled).toBe(false);
});
