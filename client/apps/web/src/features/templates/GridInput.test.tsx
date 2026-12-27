// A table and a chart are typed into cells, or pasted from a spreadsheet: nobody writes JSON.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { editPage, newPage, post, saves } from "./test/forms.tsx";

beforeEach(() => localStorage.clear());
const type = (name: string, value: string) => fireEvent.change(screen.getByLabelText(name), { target: { value } });
const paste = (name: string, text: string) =>
  fireEvent.paste(screen.getByLabelText(name), { clipboardData: { getData: () => text } as unknown as DataTransfer });
const created = (f: ReturnType<typeof newPage>["f"]) => f.of("POST", "/api/v1/artifacts/pages")[0]?.body;
const results = { slots: [{ name: "results", label: "Results", block: "table", required: true }] };

it("takes a table as column names and cells", async () => {
  const { f } = newPage("template", "sums", results);
  await screen.findByLabelText("Column 1", {}, { timeout: 3000 });
  expect(screen.queryByText(/JSON/)).toBeNull();
  type("Title needed", "Sums");
  type("Column 1", "Tên");
  type("Column 2", "Số");
  type("Row 1, Tên", "An");
  type("Row 1, Số", "007");
  fireEvent.click(screen.getByText("+ Add row"));
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(created(f)).toMatchObject({ data: { results: { columns: ["Tên", "Số"], rows: [["An", "007"]] } } }));
});
it("takes cells pasted from a spreadsheet, and says what is still wrong", async () => {
  const { f } = newPage("template", "sums", results);
  await screen.findByLabelText("Column 1", {}, { timeout: 3000 });
  type("Title needed", "Sums");
  paste("Column 1", 'Name\tNote\tSum\nAn\t"two\nlines"\t5\nBob\t\t7\n');
  expect(screen.getByDisplayValue("Bob")).toBeTruthy();
  type("Column 2", "");
  // At the column itself, and the page beside the form still shows the table.
  const said = screen.getByText("Name column 2.");
  expect(said.closest("th")).toBe(screen.getByLabelText("Column 2").closest("th"));
  expect(screen.getByLabelText("Column 2").getAttribute("aria-describedby")).toBe(said.id);
  expect(screen.queryByText("Check Results to see the page.")).toBeNull();
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/pages/preview").at(-1)?.body).toMatchObject({
      data: { results: { columns: ["Name", "Column 2", "Sum"] } },
    }),
  );
  expect(screen.getByRole("button", { name: "Create" })).toHaveProperty("disabled", true);
  type("Column 2", "Notes");
  fireEvent.click(screen.getByText("Create"));
  const rows = [
    ["An", "two\nlines", "5"],
    ["Bob", "", "7"],
  ];
  await waitFor(() => expect(created(f)).toMatchObject({ data: { results: { columns: ["Name", "Notes", "Sum"], rows } } }));
});
it("keeps the line for what is wrong with a chart, so the buttons below it stay where they are", async () => {
  newPage("template", "sums", { slots: [{ name: "sums", label: "Sums", block: "chart" }] });
  await screen.findByLabelText("Column 1", {}, { timeout: 3000 });
  const line = screen.getByRole("status");
  expect(line.textContent).toBe("");
  type("Column 2", "Seats");
  type("Row 1, Column 1", "Friday");
  type("Row 1, Seats", "many");
  expect(line.textContent).toBe("“many” in Seats is not a number.");
  type("Row 1, Seats", "72");
  expect(screen.getByRole("status")).toBe(line);
  expect(line.textContent).toBe("");
});
it("keeps the rest of the page while one part can't be drawn", async () => {
  const slots = [
    { name: "text", label: "Text", block: "text", required: true },
    { name: "sums", label: "Sums", block: "chart" },
  ];
  const { f } = newPage("template", "sums", { slots });
  fireEvent.change(await screen.findByRole("textbox", { name: "Text" }, { timeout: 3000 }), { target: { value: "Good" } });
  type("Column 1", "Month");
  expect(screen.getByText("Put names in the first column and numbers in the next ones.")).toBeTruthy();
  const asked = () => expect(f.of("POST", "/api/v1/pages/preview").at(-1)?.body).toEqual({ template: "sums", data: { text: "Good" } });
  await waitFor(asked, { timeout: 1000 });
  expect(screen.getByRole("button", { name: "Create" })).toHaveProperty("disabled", true);
});
it("has one sign for removing a row and a column", async () => {
  newPage("template", "sums", results);
  await screen.findByLabelText("Column 1", {}, { timeout: 3000 });
  const [row, column] = ["Remove row 1", "Remove Column 1"].map((name) => screen.getByRole("button", { name }));
  expect(column!.innerHTML).toBe(row!.innerHTML);
  expect(column!.textContent).toBe("");
});
it("draws a chart from cells", async () => {
  const { f } = newPage("block", "chart", {});
  await screen.findByLabelText("Column 1", {}, { timeout: 3000 });
  type("Title needed", "Sales");
  paste("Column 1", "Month\tSales\nMay\tmany\nJune\t1,200.5");
  expect(screen.getByText("“many” in Sales is not a number.")).toBeTruthy();
  type("Row 1, Sales", "900");
  fireEvent.change(screen.getByLabelText("Kind"), { target: { value: "line" } });
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() =>
    expect(created(f)).toMatchObject({
      data: {
        mark: { type: "line" },
        data: {
          values: [
            { label: "May", value: 900 },
            { label: "June", value: 1200.5 },
          ],
        },
        encoding: { x: { title: "Month" }, y: { title: "Sales" } },
      },
    }),
  );
});
it("opens a table that is there, and keeps the numbers nobody touched", async () => {
  const value = {
    columns: ["Name", "Sum"],
    rows: [
      ["An", 5],
      ["Bob", null],
    ],
  };
  const { f } = editPage(post("table", [{ name: "block", block: "table", label: "", value }]), saves);
  fireEvent.click(await screen.findByRole("button", { name: "Edit Table" }, { timeout: 3000 }));
  fireEvent.change(await screen.findByLabelText("Row 2, Sum"), { target: { value: "6" } });
  fireEvent.click(screen.getByText("Save version"));
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/artifacts/t1/page")[0]?.body).toEqual({
      save_id: expect.any(String),
      base_version: 1,
      data: {
        columns: ["Name", "Sum"],
        rows: [
          ["An", 5],
          ["Bob", "6"],
        ],
      },
    }),
  );
});
