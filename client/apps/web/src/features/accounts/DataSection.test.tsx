import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { DataSection } from "./DataSection.tsx";

describe("DataSection", () => {
  it("links the export and imports a picked file", async () => {
    const { services } = makeServices({});
    const upload = vi.fn(async () => ({ artifacts: 4, files: 2 }));
    renderWith(<DataSection upload={upload} />, services);
    const link = screen.getByRole("link", { name: "Export everything" });
    expect(link.getAttribute("href")).toBe("/v1/account/export");
    expect(link.hasAttribute("download")).toBe(true);
    const file = new File(["zip"], "cadenza-export.zip", { type: "application/zip" });
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [file] } });
    expect(await screen.findByText("Added 4 artifacts and 2 files")).toBeTruthy();
    expect(upload).toHaveBeenCalledWith(file);
  });

  it("shows why an import was refused", async () => {
    const { services } = makeServices({});
    const upload = vi.fn(async () => {
      throw new Error("this server already has what this export holds");
    });
    renderWith(<DataSection upload={upload} />, services);
    fireEvent.change(screen.getByLabelText("Import an export"), { target: { files: [new File(["x"], "a.zip")] } });
    expect(await screen.findByRole("alert")).toBeTruthy();
  });
});
