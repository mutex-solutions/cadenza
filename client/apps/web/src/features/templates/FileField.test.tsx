// A picture field shows the picture it holds, whichever row it stands in, and lets go of it.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { editPage, entry, newPage, post, saves } from "./test/forms.tsx";

beforeEach(() => localStorage.clear());
const ref = (name: string, sha256: string) => ({ name, sha256, size: 3, type: "image/webp" });
const definition = { fields: [{ name: "rows", type: "list", fields: [{ name: "pic", type: "picture" }] }] };

it("names the picture that is left when a row before it goes", async () => {
  let n = 0;
  const { f, services } = newPage("block", "photos", definition, {}, "agent");
  services.upload = async (files) => files.map((x) => ref(x.name, `hash${++n}`));
  fireEvent.change(await screen.findByLabelText(/^Title/, {}, { timeout: 3000 }), { target: { value: "Photos" } });
  for (const name of ["one.png", "two.png"]) {
    fireEvent.click(screen.getByText("+ Add row"));
    fireEvent.change(screen.getAllByLabelText("Pic").at(-1)!, { target: { files: [new File(["x"], name, { type: "image/png" })] } });
    expect(await screen.findByText(name)).toBeTruthy();
  }
  // Both are seen at once: the server gives out a file only when it is saved in something.
  const thumbs = () => [...document.querySelectorAll<HTMLImageElement>(".file img")].map((i) => i.src.split(":")[0]);
  await waitFor(() => expect(thumbs()).toEqual(["blob", "blob"]));
  fireEvent.click(screen.getAllByRole("button", { name: "Remove Rows 1" })[0]!);
  expect(screen.queryByText("one.png")).toBeNull();
  expect(screen.getByText("two.png")).toBeTruthy();
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/artifacts/pages")[0]?.body).toMatchObject({ data: { rows: [{ pic: ref("two.png", "hash2") }] } }),
  );
});
it("shows the picture a page already has, and takes it out", async () => {
  const block = { name: "photos", version: 1, data: { photo: ref("harbour.webp", "h1"), day: "Monday" } };
  const page = post("photos", [{ name: "photos", label: "Photos", block: "webpage", value: { file: { ...ref("p", "x"), block } } }]);
  const fields = [
    { name: "photo", type: "picture" },
    { name: "day", type: "text" },
  ];
  const { f, services } = editPage(page, {
    ...saves,
    "GET /api/v1/catalog/block/photos": () => ({
      body: { entry: entry("block", "photos", "agent"), definition: { fields }, versions: [] },
    }),
  });
  services.resolveFile = async (hash) => `/file/${hash}`;
  fireEvent.click(await screen.findByRole("button", { name: "Edit Photos" }, { timeout: 3000 }));
  expect(await screen.findByText("harbour.webp")).toBeTruthy();
  await waitFor(() => expect(document.querySelector(".dlg img")?.getAttribute("src")).toBe("/file/h1"));
  fireEvent.click(screen.getByRole("button", { name: "Remove harbour.webp" }));
  expect(screen.getByLabelText<HTMLInputElement>("Photo").type).toBe("file");
  fireEvent.click(screen.getByText("Save version"));
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/artifacts/t1/page")[0]?.body).toEqual({
      save_id: expect.any(String),
      base_version: 1,
      data: { day: "Monday" },
    }),
  );
});
it("asks for a picture in plain words, with one button", async () => {
  const slots = [
    { name: "photo", label: "Photo", block: "image" },
    { name: "clip", label: "Clip", block: "video" },
  ];
  newPage("template", "trip", { slots });
  const field = await screen.findByLabelText<HTMLInputElement>("Picture", {}, { timeout: 3000 });
  expect(field.type).toBe("file");
  expect(field.labels![1]!.textContent).toBe("Choose a picture");
  expect(field.labels![1]!.className).toBe("btn");
  expect(screen.getByText("Choose a video")).toBeTruthy();
  expect(screen.getByLabelText("Description")).toBeTruthy();
  expect(screen.queryByText("Alt")).toBeNull();
});
