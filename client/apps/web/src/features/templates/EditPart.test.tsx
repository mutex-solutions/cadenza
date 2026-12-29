// The parts of a page made from a built-in template are corrected in place, with everything else as it was.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { editPage, entry, newPage, post, saves } from "./test/forms.tsx";

beforeEach(() => localStorage.clear());
const md = (text: string) => ({ md: text, html: `<p>${text}</p>` });
const slots = [
  { name: "summary", block: "text", label: "Summary", value: md("Al is well") },
  { name: "done", block: "list", label: "Done", value: [md("One"), md("Two")] },
  { name: "blockers", block: "callout", label: "Blockers", value: { tone: "warning", text: md("Waiting") } },
  { name: "added_1", block: "text", label: "", value: md("Later"), added: true },
];
const definition = {
  slots: [
    { name: "summary", block: "text", label: "Summary", required: true, max: 1000, hint: "Where things stand" },
    { name: "done", block: "list", label: "Done" },
    { name: "blockers", block: "callout", label: "Blockers" },
  ],
};
const progress = {
  "GET /api/v1/catalog/template/progress": () => ({ body: { entry: entry("template", "progress"), definition } }),
  ...saves,
};

it("corrects a part of a page from a built-in template and keeps the other parts", async () => {
  const { f } = editPage(post("progress", slots), progress);
  fireEvent.click(await screen.findByRole("button", { name: "Edit Summary" }, { timeout: 3000 }));
  const summary = await screen.findByDisplayValue("Al is well");
  expect((summary as HTMLTextAreaElement).maxLength).toBe(1000);
  fireEvent.change(summary, { target: { value: "All is well" } });
  fireEvent.click(screen.getByText("Save version"));
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/artifacts/t1/page")[0]?.body).toEqual({
      save_id: expect.any(String),
      base_version: 1,
      data: { summary: "All is well", done: ["One", "Two"], blockers: { tone: "warning", text: "Waiting" } },
    }),
  );
});
it("opens the form of a new page whose list is named constructor", async () => {
  const fields = [
    { name: "constructor", type: "list", label: "Builders", fields: [{ name: "constructor", type: "text", label: "Builder" }] },
  ];
  newPage("block", "crew", { fields }, {}, "yours");
  fireEvent.click(await screen.findByRole("button", { name: "+ Add row" }, { timeout: 3000 }));
  expect((await screen.findByLabelText<HTMLInputElement>("Builder")).value).toBe("");
});
it("fills a part's own fields, and leaves out a part that was emptied", async () => {
  const { f } = editPage(post("progress", slots), progress);
  fireEvent.click(await screen.findByRole("button", { name: "Edit Blockers" }, { timeout: 3000 }));
  expect((await screen.findByLabelText<HTMLSelectElement>("Tone")).value).toBe("warning");
  fireEvent.click(screen.getByRole("button", { name: "Back" }));
  fireEvent.click(screen.getByRole("button", { name: "Edit Done" }));
  const done = await screen.findByRole<HTMLTextAreaElement>("textbox", { name: "Done" });
  expect(done.value).toBe("One\nTwo");
  fireEvent.change(done, { target: { value: "" } });
  fireEvent.click(screen.getByText("Save version"));
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/artifacts/t1/page")[0]?.body).toEqual({
      save_id: expect.any(String),
      base_version: 1,
      data: { summary: "Al is well", blockers: { tone: "warning", text: "Waiting" } },
    }),
  );
});
it("corrects a page made from one built-in block, with a figure that is words", async () => {
  const numbers = [{ label: "Sales", value: "₫412M", before: 380, delta: "+8%", unit: "", good: "up" }];
  const page = post("metrics", [{ name: "block", block: "metrics", label: "", value: numbers }]);
  const { f } = editPage(page, saves);
  fireEvent.click(await screen.findByRole("button", { name: "Edit Key numbers" }, { timeout: 3000 }));
  fireEvent.change(await screen.findByLabelText("Before"), { target: { value: "390" } });
  expect(screen.getByLabelText<HTMLInputElement>("Value").value).toBe("₫412M");
  fireEvent.click(screen.getByText("Save version"));
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/artifacts/t1/page")[0]?.body).toEqual({
      save_id: expect.any(String),
      base_version: 1,
      data: [{ label: "Sales", value: "₫412M", before: 390, delta: "+8%", good: "up" }],
    }),
  );
});
it("offers no Edit on parts an agent laid out itself", async () => {
  editPage(post("@pages", slots), saves);
  expect(await screen.findByText("Summary")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Edit Summary" })).toBeNull();
});
