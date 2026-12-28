import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { ExportDialog } from "./ExportDialog.tsx";

afterEach(() => vi.restoreAllMocks());

const file = { sha256: "a".repeat(64), size: 9, type: "application/octet-stream", name: "plan.cadenza" };

it("opens another source's link only where that source can keep a file", async () => {
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
  let url = `${location.origin}/api/v1/me`;
  const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/export": () => ({ body: { file, url, version: 1 } }) });
  services.source = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };
  const saved = vi.fn();
  renderWith(<ExportDialog id="t_1" title="Plan" onClose={vi.fn()} onSaved={saved} />, services);
  const asked = () => f.of("POST", "/api/v1/artifacts/t_1/export").length;
  const save = () => screen.getByRole<HTMLButtonElement>("button", { name: "Save file" });
  for (url of [url, "http://127.0.0.1:9000/x", "javascript:x()"]) {
    const before = asked();
    fireEvent.click(save());
    await waitFor(() => expect(asked() > before && !save().disabled).toBe(true));
    expect(screen.getByText("Couldn't download the file. Try again.")).toBeTruthy();
  }
  expect(click).not.toHaveBeenCalled();
  expect(saved).not.toHaveBeenCalled();
  url = "https://work.example/blob/x?sig=1";
  fireEvent.click(save());
  await waitFor(() => expect(saved).toHaveBeenCalledWith("plan.cadenza"));
  expect(click).toHaveBeenCalledTimes(1);
});
