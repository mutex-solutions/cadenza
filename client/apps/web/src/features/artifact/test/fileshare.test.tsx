import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, press, renderWith } from "../../../app/test/helpers.tsx";
import { AddMenu } from "../AddMenu.tsx";
import { key, openArtifact, ownView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => ({
  loadThrough: () => undefined,
  renderPost: (el: HTMLElement) => ({ element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, show() {}, destroy() {} }),
}));

afterEach(() => vi.restoreAllMocks());

const noNewFiles = () => ({ body: { uploads: [], existing: [] } });
const preview = {
  status: "needs_ok",
  title: "Launch notes",
  version: 3,
  files: 2,
  sender: { name: "Mai Tran", fingerprint: "3f2a-91c0-77de", new: true },
};

describe(".cadenza files", () => {
  it("⋯ → Export as a file saves a signed file", async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
    const { f } = openArtifact(ownView("upload"), {
      "POST /api/v1/artifacts/t1/export": () => ({
        status: 201,
        body: {
          file: { sha256: "a".repeat(64), size: 9, type: "application/octet-stream", name: "copy-rules.cadenza" },
          url: "/f/x",
          sender_name: "Alex",
          version: 1,
          note: "",
        },
      }),
    });
    await screen.findByRole("heading", { level: 1 });
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.click(screen.getByRole("menuitem", { name: /Export as a file/ }));
    const dialog = screen.getByRole("dialog", { name: "Export as a file" });
    expect(within(dialog).getByText("copy-rules.cadenza")).toBeTruthy();
    // The dialog names the version on screen, and that is the one saved.
    expect(within(dialog).getByText(/Version 1 · signed/)).toBeTruthy();
    expect(within(dialog).getByText(/can pass it on like any file/)).toBeTruthy();
    fireEvent.change(within(dialog).getByRole("textbox", { name: "Your name, as the file shows it" }), { target: { value: "Alex" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save file" }));
    expect(await screen.findByText("Saved copy-rules.cadenza")).toBeTruthy();
    expect(f.of("POST", "/api/v1/artifacts/t1/export")[0]?.body).toEqual({ sender_name: "Alex", version: 1 });
    expect(click).toHaveBeenCalled();
  });

  it("previews the name of the older version being exported", async () => {
    const view = ownView("canvas", { posts: 2 });
    const first = { ...view.posts[0]!, title: "Kế hoạch sớm" };
    openArtifact({ ...view, posts: [first, { ...first, id: "p_2", seq: 2, title: "Final plan" }] });
    await screen.findByRole("heading", { level: 1 });
    key("h");
    expect(screen.getByText("Version 1 of 2")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.click(screen.getByRole("menuitem", { name: /Export as a file/ }));
    expect(screen.getByRole("dialog", { name: "Export as a file" }).textContent).toContain("kế-hoạch-sớm.cadenza");
  });

  it("an artifact opened from a file says where it came from", async () => {
    const view = ownView("upload");
    openArtifact({ ...view, origin: { sender: "Mai Tran", fingerprint: "3f2a", title: "Launch notes", version: 3, opened_at: 1 } });
    expect(await screen.findByText(/From a file ·/)).toBeTruthy();
    expect(screen.getByText("Mai Tran")).toBeTruthy();
  });

  it("+ → Open a .cadenza file shows someone new first, then opens it", async () => {
    let calls = 0;
    const { services, f } = makeServices({
      "POST /api/v1/uploads": noNewFiles,
      "POST /api/v1/artifact-files/open": () => ({ body: ++calls === 1 ? preview : { ...preview, status: "opened", artifact_id: "t_7" } }),
    });
    renderWith(<AddMenu />, services);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    fireEvent.click(screen.getByRole("menuitem", { name: /Open a .cadenza file/ }));
    const dialog = await screen.findByRole("dialog", { name: "Open a .cadenza file" });
    // Over the whole window, not inside the library's header that opened it.
    expect(dialog.closest(".cz-scrim")?.parentElement).toBe(document.body);
    const input = dialog.querySelector("input[type=file]") as HTMLInputElement;
    // The keyboard reaches Choose a file: it is a button, focused when the window opens, and it opens the picker.
    const chooseFile = within(dialog).getByRole("button", { name: "Choose a file" });
    await waitFor(() => expect(document.activeElement).toBe(chooseFile));
    const picked = vi.spyOn(input, "click").mockImplementation(() => {});
    fireEvent.click(chooseFile);
    expect(picked).toHaveBeenCalledTimes(1);
    fireEvent.change(input, { target: { files: [new File(["text"], "notes.txt")] } });
    expect(await within(dialog).findByText("Choose a .cadenza file.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(0);
    fireEvent.change(input, { target: { files: [new File(["PK"], "notes.CADENZA")] } });
    expect(await within(dialog).findByText(/is new to you/)).toBeTruthy();
    expect(within(dialog).getByText("Mai Tran")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Open it" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t_7"));
    const bodies = f.of("POST", "/api/v1/artifact-files/open").map((c) => (c.body as { accept: boolean }).accept);
    expect(bodies).toEqual([false, true]);
  });

  /** Picks a file the account already has as t_3, at the same version. */
  async function pickOneYouHave() {
    const have = { artifact_id: "t_3", title: "Launch notes, mine", version: 3 };
    const made = makeServices({
      "POST /api/v1/uploads": noNewFiles,
      "POST /api/v1/artifact-files/open": (c) => ({
        body: (c.body as { check: boolean }).check
          ? { ...preview, status: "have_it", have }
          : { ...preview, status: "opened", artifact_id: "t_8" },
      }),
    });
    renderWith(<AddMenu />, made.services);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    fireEvent.click(screen.getByRole("menuitem", { name: /Open a .cadenza file/ }));
    const dialog = await screen.findByRole("dialog", { name: "Open a .cadenza file" });
    fireEvent.change(dialog.querySelector("input[type=file]") as HTMLInputElement, {
      target: { files: [new File(["PK"], "notes.cadenza")] },
    });
    expect(await within(dialog).findByText("You already have this: Launch notes, mine (v3).")).toBeTruthy();
    // Choose a file is gone: the safe choice has the focus.
    await waitFor(() => expect(document.activeElement).toBe(within(dialog).getByRole("button", { name: "Open" })));
    return { dialog, opens: () => made.f.of("POST", "/api/v1/artifact-files/open") };
  }

  it("a file you already have opens the one you have, and adds nothing", async () => {
    const { dialog, opens } = await pickOneYouHave();
    fireEvent.click(within(dialog).getByRole("button", { name: "Open" }));
    expect(location.pathname).toBe("/a/t_3");
    expect(opens()).toHaveLength(1);
  });

  it("a double click on Open it opens nothing yet when you turn out to have the file", async () => {
    history.replaceState(null, "", "/");
    const have = { artifact_id: "t_3", title: "Launch notes, mine", version: 3 };
    const { services } = makeServices({
      "POST /api/v1/uploads": noNewFiles,
      "POST /api/v1/artifact-files/open": (c) => ({
        body: (c.body as { accept: boolean }).accept ? { ...preview, status: "have_it", have } : preview,
      }),
    });
    renderWith(<AddMenu />, services);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    fireEvent.click(screen.getByRole("menuitem", { name: /Open a .cadenza file/ }));
    const dialog = await screen.findByRole("dialog", { name: "Open a .cadenza file" });
    fireEvent.change(dialog.querySelector("input[type=file]")!, { target: { files: [new File(["PK"], "notes.cadenza")] } });
    press(await within(dialog).findByRole("button", { name: "Open it" }));
    press(await within(dialog).findByRole("button", { name: "Open" }), 2);
    expect(location.pathname).not.toBe("/a/t_3");
    press(within(dialog).getByRole("button", { name: "Open" }));
    expect(location.pathname).toBe("/a/t_3");
  });

  it("Add anyway opens a file you already have as a new artifact", async () => {
    const { dialog, opens } = await pickOneYouHave();
    fireEvent.click(within(dialog).getByRole("button", { name: "Add anyway" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t_8"));
    expect(opens()[1]?.body).toMatchObject({ accept: true, check: false });
  });
});
