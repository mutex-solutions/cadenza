// The page beside a form shows a picture that was just chosen: the server gives it out only once the page is made.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as viewer from "@cadenza/viewer";
import { newPage } from "./test/forms.tsx";

vi.mock("@cadenza/viewer", { spy: true });

beforeEach(() => {
  localStorage.clear();
  // Everything is on the screen at once.
  vi.stubGlobal("IntersectionObserver", undefined);
});
afterEach(() => vi.unstubAllGlobals());
const trip = { slots: [{ name: "photo", label: "Photo", block: "image", required: true }] };
const page = () => document.querySelector(".pane-page")!;
/** The form, on a server that answers for the file with this status. */
function open(sha256: string, status: number) {
  const file = { name: "lake.webp", sha256, size: 3, type: "image/webp" };
  const shown = newPage("template", "trip", trip, {
    "POST /api/v1/pages/preview": () => ({
      body: { view: { template: "trip", slots: [{ name: "photo", block: "image", label: "Photo", value: { file } }] } },
    }),
    [`GET /api/v1/files/${sha256}`]: () => ({
      status,
      body: { error: { kind: status === 404 ? "not_found" : "unavailable", message: "file not found" } },
    }),
  });
  shown.services.upload = async () => [file];
  return shown;
}
async function choose() {
  const picture = new File(["x"], "lake.png", { type: "image/png" });
  fireEvent.change(await screen.findByLabelText("Picture", {}, { timeout: 3000 }), { target: { files: [picture] } });
  await screen.findByText("lake.webp");
}
const drawn = () => waitFor(() => expect(page().querySelector(".cz-image")).not.toBeNull(), { timeout: 2000 });
const asked = (f: ReturnType<typeof newPage>["f"], sha256: string) =>
  waitFor(() => expect(f.calls.filter((c) => c.url.includes(`/files/${sha256}`)).length).toBeGreaterThan(1), { timeout: 2000 });

it("has its charts change with the theme", async () => {
  open("a1", 404);
  await choose();
  await drawn();
  expect(vi.mocked(viewer.renderPost).mock.lastCall![2].followsLook).toBe(true);
});
it("shows a picture that was just chosen", async () => {
  open("a1", 404);
  await choose();
  await drawn();
  await waitFor(() => expect(page().querySelector("img")?.getAttribute("src")).toMatch(/^blob:/), { timeout: 1000 });
  expect(page().textContent).not.toContain("Can't load");
});
/** As a reload leaves it: the form is kept, the bytes are not in the page. */
async function reopened(sha256: string, status: number) {
  const file = { name: "lake.webp", sha256, size: 3, type: "image/webp" };
  const first = open("other", status);
  first.services.upload = async () => [file];
  const { keptForm } = await import("./keptForm.ts");
  const { HOME } = await import("../../app/unsentWords.ts");
  keptForm(HOME, "page/template/trip").keep({ values: { photo: { file } }, title: "Trip" });
  first.unmount();
  const { f } = open(sha256, status);
  await screen.findByText("lake.webp", {}, { timeout: 3000 });
  await drawn();
  // Once for the small picture in the form, once for the page.
  await asked(f, sha256);
  await new Promise((r) => setTimeout(r, 0));
}
it("keeps the place of a picture empty when only the form was kept", async () => {
  await reopened("b2", 404);
  expect(page().querySelector(".cz-image img")).not.toBeNull();
  expect(page().textContent).not.toContain("Can't load");
});
it("says so when the picture really can't be loaded", async () => {
  await reopened("c3", 503);
  await waitFor(() => expect(page().textContent).toContain("Can't load this image right now."));
});
