import { act, fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ServicesProvider } from "../../app/services.tsx";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { DataSection } from "./DataSection.tsx";

describe("DataSection", () => {
  it("links the export", () => {
    const { services } = makeServices({});
    renderWith(<DataSection account="o_1" upload={vi.fn()} />, services);
    const link = screen.getByRole("link", { name: "Export everything" });
    expect(link.getAttribute("href")).toBe("/api/v1/account/export");
    expect(link.hasAttribute("download")).toBe(true);
    // The export holds no list of people, so the line does not promise one.
    expect(screen.getByText("Artifacts, files, versions, permissions and settings in one file.")).toBeTruthy();
  });

  it("says an import replaces the settings before it imports, then reloads what it replaced", async () => {
    const { services } = makeServices({});
    const changed = vi.spyOn(services.library, "changed");
    const upload = vi.fn(async () => ({ artifacts: 4, files: 2 }));
    const onImported = vi.fn();
    renderWith(<DataSection account="o_1" upload={upload} onImported={onImported} />, services);
    const file = new File(["zip"], "cadenza-export.zip", { type: "application/zip" });
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [file] } });
    const dialog = screen.getByRole("dialog");
    expect(dialog.textContent).toContain(
      "This sets this account's agent access levels and retention settings to the export's, or to the defaults if the export has none.",
    );
    expect(dialog.textContent).toContain("empty account");
    expect(upload).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Import" }));
    expect(await screen.findByText("Added 4 artifacts and 2 files")).toBeTruthy();
    expect(upload).toHaveBeenCalledWith(file, "o_1");
    expect(changed).toHaveBeenCalled();
    expect(onImported).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("imports nothing when the warning is cancelled", () => {
    const { services } = makeServices({});
    const upload = vi.fn(async () => ({ artifacts: 1, files: 0 }));
    const onImported = vi.fn();
    renderWith(<DataSection account="o_1" upload={upload} onImported={onImported} />, services);
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [new File(["x"], "a.zip")] } });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(upload).not.toHaveBeenCalled();
    expect(onImported).not.toHaveBeenCalled();
  });

  it("shows why an import was refused, and keeps the warning open", async () => {
    const { services } = makeServices({});
    const upload = vi.fn(async () => {
      throw new Error("this server already has what this export holds");
    });
    renderWith(<DataSection account="o_1" upload={upload} />, services);
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [new File(["x"], "a.zip")] } });
    fireEvent.click(screen.getByRole("button", { name: "Import" }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("refuses to import into another account than the one that chose the file", async () => {
    const { services } = makeServices({});
    const upload = vi.fn(async () => ({ artifacts: 1, files: 0 }));
    const r = renderWith(<DataSection account="o_1" upload={upload} />, services);
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [new File(["x"], "a.zip")] } });
    // The session changes before the warning is confirmed.
    r.rerender(
      <ServicesProvider value={services}>
        <DataSection account="o_2" upload={upload} />
      </ServicesProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Import" }));
    expect((await screen.findByRole("alert")).textContent).toContain("another account");
    expect(upload).not.toHaveBeenCalled();
  });

  it("names the account that chose the file, so the server refuses a session another tab switched", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/account/import": () => ({
        status: 409,
        body: { error: { kind: "conflict", message: "this import was meant for another account than the one signed in now" } },
      }),
    });
    const onImported = vi.fn();
    renderWith(<DataSection account="o_1" onImported={onImported} />, services);
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [new File(["x"], "a.zip")] } });
    fireEvent.click(screen.getByRole("button", { name: "Import" }));
    expect((await screen.findByRole("alert")).textContent).toContain("meant for another account");
    const sent = f.of("POST", "/api/v1/account/import");
    expect(sent).toHaveLength(1);
    expect(new URL(sent[0]!.url, "http://x").searchParams.get("account")).toBe("o_1");
    expect(onImported).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("can't be cancelled, and takes no other file, while an import is running", async () => {
    const { services } = makeServices({});
    let finish!: (out: { artifacts: number; files: number }) => void;
    const upload = vi.fn(() => new Promise<{ artifacts: number; files: number }>((resolve) => (finish = resolve)));
    renderWith(<DataSection account="o_1" upload={upload} />, services);
    const input = screen.getByLabelText("Import an export") as HTMLInputElement;
    fireEvent.change(input, { target: { files: [new File(["x"], "a.zip")] } });
    expect(input.disabled).toBe(true);
    const dialog = screen.getByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Import" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Import" }));
    expect(upload).toHaveBeenCalledTimes(1);
    const cancel = within(dialog).getByRole("button", { name: "Cancel" }) as HTMLButtonElement;
    expect(cancel.disabled).toBe(true);
    fireEvent.click(cancel);
    fireEvent.keyDown(dialog, { key: "Escape" });
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(input.disabled).toBe(true);
    await act(async () => finish({ artifacts: 2, files: 0 }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByText("Added 2 artifacts and 0 files")).toBeTruthy();
    expect(input.disabled).toBe(false);
  });
});
