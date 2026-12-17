import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { DataSection } from "./DataSection.tsx";

describe("DataSection", () => {
  it("links the export", () => {
    const { services } = makeServices({});
    renderWith(<DataSection upload={vi.fn()} />, services);
    const link = screen.getByRole("link", { name: "Export everything" });
    expect(link.getAttribute("href")).toBe("/v1/account/export");
    expect(link.hasAttribute("download")).toBe(true);
  });

  it("says an import replaces the settings before it imports, then reloads what it replaced", async () => {
    const { services } = makeServices({});
    const changed = vi.spyOn(services.library, "changed");
    const upload = vi.fn(async () => ({ artifacts: 4, files: 2 }));
    const onImported = vi.fn();
    renderWith(<DataSection upload={upload} onImported={onImported} />, services);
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
    expect(upload).toHaveBeenCalledWith(file);
    expect(changed).toHaveBeenCalled();
    expect(onImported).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("imports nothing when the warning is cancelled", () => {
    const { services } = makeServices({});
    const upload = vi.fn(async () => ({ artifacts: 1, files: 0 }));
    const onImported = vi.fn();
    renderWith(<DataSection upload={upload} onImported={onImported} />, services);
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
    renderWith(<DataSection upload={upload} />, services);
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [new File(["x"], "a.zip")] } });
    fireEvent.click(screen.getByRole("button", { name: "Import" }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
});
