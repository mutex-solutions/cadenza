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
  expect(screen.getByText("Name column 2.")).toBeTruthy();
  expect(screen.getByText("Check Results to see the page.")).toBeTruthy();
  type("Column 2", "Notes");
  fireEvent.click(screen.getByText("Create"));
  const rows = [
    ["An", "two\nlines", "5"],
    ["Bob", "", "7"],
  ];
  await waitFor(() => expect(created(f)).toMatchObject({ data: { results: { columns: ["Name", "Notes", "Sum"], rows } } }));
});
it("draws a chart from cells", async () => {
  const { f } = newPage("block", "chart", {});
  await screen.findByLabelText("Column 1", {}, { timeout: 3000 });
  type("Title needed", "Sales");
  paste("Column 1", "Month\tSales\nMay\tmany\nJune\t1,200");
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
            { label: "June", value: 1200 },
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
