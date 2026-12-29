// Templates and blocks with a title of their own: where it shows, and the form that takes it.
import { Suspense } from "react";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { nameOf, plainTitle, titleTooLong } from "./catalog.ts";
import Templates from "./Templates.tsx";

beforeEach(() =>
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  ),
);
const report = { kind: "template", name: "bao-cao-tuan", title: "Báo cáo tuần", source: "agent", group: "yours", version: 1, use_for: "" };
const definition = { name: "bao-cao-tuan", slots: [{ name: "card", block: "the-tuan" }], example: {} };
function show(path: string, api: Parameters<typeof makeServices>[0], features = ["templates", "template-titles"]) {
  const { services, f } = makeServices(api);
  heardFeatures(services.client, features);
  renderWith(
    <Suspense>
      <Templates params={{ "*": path }} />
    </Suspense>,
    services,
  );
  return f;
}
const catalog = (...items: object[]) => ({ "GET /api/v1/catalog": () => ({ body: { recent: [], items } }) });

it("shows titles on cards and finds them with and without accents, by title and by name", async () => {
  show("browse", catalog(report));
  expect(await screen.findByText("Báo cáo tuần")).toBeTruthy();
  for (const q of ["báo cáo", "bao cao", "bao-cao-tuan", "TUẦN"]) {
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: q } });
    expect(screen.queryByText("Báo cáo tuần"), q).toBeTruthy();
  }
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "tháng" } });
  expect(screen.queryByText("Báo cáo tuần")).toBeNull();
  expect(screen.queryByText(/bao-cao-tuan/)).toBeNull();
});
it("tells two of the same title apart by their names", async () => {
  show("browse", catalog(report, { ...report, name: "bao-cao-hai" }));
  expect(await screen.findByText(/Yours · bao-cao-tuan/)).toBeTruthy();
  expect(screen.getByText(/Yours · bao-cao-hai/)).toBeTruthy();
});
it("shows the title on the template's page, its blocks' titles, and what the waiting version will be called", async () => {
  show("item/template/bao-cao-tuan", {
    "GET /api/v1/catalog/template/bao-cao-tuan": () => ({
      body: {
        entry: { ...report, waiting_version: 2 },
        definition,
        used_in: [],
        blocks: [{ name: "the-tuan", version: 1, in_use: 2 }],
        titles: { "the-tuan": "Thẻ tuần" },
        versions: [2, 1].map((version) => ({ version, definition: { ...definition, title: version === 2 ? "Tổng kết" : report.title } })),
      },
    }),
    "GET /api/v1/catalog/block/the-tuan": () => ({ body: { entry: {}, definition: {}, versions: [] } }),
    "POST /api/v1/catalog/check": () => ({ body: { entry: report } }),
  });
  expect(await screen.findByRole("heading", { name: "Báo cáo tuần" })).toBeTruthy();
  expect(screen.getByText("It will be called “Tổng kết”.")).toBeTruthy();
  expect(screen.getByText("Uses Thẻ tuần version 1. Version 2 is in use now.")).toBeTruthy();
  expect(screen.getByText("Thẻ tuần")).toBeTruthy();
  // The sentence for an agent keeps the name, which is its key.
  expect(screen.getByText("Change the template bao-cao-tuan: …")).toBeTruthy();
});

const pasted = { ...definition, name: "week" };
function paste(entry: object, extra: object = {}, features?: string[]) {
  const f = show(
    "paste",
    {
      "POST /api/v1/catalog/check": () => ({ body: { entry: { ...report, ...entry }, definition: pasted, ...extra } }),
      "POST /api/v1/catalog": () => ({ body: { name: "x", kind: "template" } }),
    },
    features,
  );
  fireEvent.change(screen.getByLabelText("Template"), { target: { value: JSON.stringify(pasted) } });
  return f;
}
const type = async (label: string, value: string) => fireEvent.change(await screen.findByLabelText(label), { target: { value } });
const nameNow = () => screen.getByLabelText<HTMLInputElement>("Name").value;
const sent = async (f: ReturnType<typeof paste>) => {
  fireEvent.click(screen.getByText("Save template"));
  await waitFor(() => expect(f.calls.some((c) => c.url.endsWith("/catalog"))).toBe(true));
  return f.calls.find((c) => c.url.endsWith("/catalog"))?.body as Record<string, unknown>;
};
it("makes the name from the title until somebody changes the name", async () => {
  const f = paste({ name: "week", title: undefined });
  await type("Title", "Đánh giá  tuần");
  expect(nameNow()).toBe("danh-gia-tuan");
  await type("Name", "danh-gia");
  await type("Title", "Đánh giá tháng");
  expect(nameNow()).toBe("danh-gia");
  expect(await sent(f)).toMatchObject({ title: "Đánh giá tháng", name: "danh-gia" });
});
it("keeps the name of one that is there already, and sends no title nobody gave", async () => {
  const f = paste({ name: "week", title: undefined }, { exists: true });
  await type("Title", "Tuần này");
  expect(nameNow()).toBe("week");
  await type("Title", "Week");
  expect(await sent(f)).toEqual({ text: JSON.stringify(pasted), name: "week" });
});
it("takes a pasted title away when it is emptied", async () => {
  const f = paste({ name: "week", title: "Tuần" }, { exists: true });
  await type("Title", "");
  expect(await sent(f)).toMatchObject({ title: "" });
});
it("still sends the title after a warning about its name was shown", async () => {
  let checks = 0;
  const f = show("paste", {
    "POST /api/v1/catalog/check": (call) => {
      const { name, title } = call.body as { name?: string; title?: string };
      return { body: { entry: { ...report, name: name ?? "week", title }, definition: pasted, warnings: checks++ ? ["Replaces it"] : [] } };
    },
    "POST /api/v1/catalog": () => ({ body: { name: "x", kind: "template" } }),
  });
  fireEvent.change(screen.getByLabelText("Template"), { target: { value: JSON.stringify(pasted) } });
  await type("Title", "Tổng kết");
  fireEvent.click(screen.getByText("Save template"));
  expect(await screen.findByText("Replaces it")).toBeTruthy();
  expect(await sent(f)).toMatchObject({ title: "Tổng kết", name: "tong-ket" });
});
it("keeps the form when the name can't be used", async () => {
  let checks = 0;
  show("paste", {
    "POST /api/v1/catalog/check": () => ({
      body: checks++ ? { entry: {}, problems: ['"plan" is a built-in name'] } : { entry: { ...report, name: "week" }, definition: pasted },
    }),
  });
  fireEvent.change(screen.getByLabelText("Template"), { target: { value: JSON.stringify(pasted) } });
  await type("Title", "Plan");
  fireEvent.click(screen.getByText("Save template"));
  expect((await screen.findByRole("alert")).textContent).toContain("built-in name");
  expect(screen.getByLabelText<HTMLInputElement>("Title").value).toBe("Plan");
});
it("refuses a title that is too long before it is sent", async () => {
  paste({ name: "week", title: undefined });
  await type("Title", "ế".repeat(81));
  expect(screen.getByRole("alert").textContent).toBe("Use up to 80 characters for the title.");
  expect(screen.getByText<HTMLButtonElement>("Save template").disabled).toBe(true);
});
it("asks an older server only for a name", async () => {
  const f = paste({ name: "week", title: undefined }, {}, ["templates"]);
  expect((await screen.findByLabelText<HTMLInputElement>("Name")).value).toBe("Week");
  expect(screen.queryByLabelText("Title")).toBeNull();
  expect(await sent(f)).toEqual({ text: JSON.stringify(pasted), name: "week" });
});
it.each([
  ["Báo cáo tuần", "bao-cao-tuan"],
  ["2026: Đơn hàng", "don-hang"],
  ["週報", ""],
  ["Tổng hợp toàn bộ những việc đã làm trong tuần", "tong-hop-toan-bo-nhung-viec-da-lam-trong"],
  ["a".repeat(60), "a".repeat(40)],
])("makes a name the server takes from %s", (title, name) => expect(nameOf(title)).toBe(name));
it("counts characters as people do and drops marks nobody sees", () => {
  expect(titleTooLong("😀".repeat(80))).toBe(false);
  expect(titleTooLong("🇻🇳".repeat(80))).toBe(false);
  expect(titleTooLong("🇻🇳".repeat(81))).toBe(true);
  expect(plainTitle("a\u202eb\nc")).toBe("a b c");
});
