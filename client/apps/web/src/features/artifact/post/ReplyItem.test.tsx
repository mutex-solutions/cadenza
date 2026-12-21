import { fireEvent, screen, waitFor } from "@testing-library/react";
import { it, expect, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { ReplyItem } from "./ReplyItem.tsx";

it("downloads a reply file without opening a window", async () => {
  const { services } = makeServices({});
  const open = vi.spyOn(window, "open").mockReturnValue(null);
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  try {
    renderWith(
      <ReplyItem
        reply={{
          id: "r",
          thread: "t",
          kind: "note",
          delivered: false,
          created_at: 1,
          files: [{ name: "copy.pdf", size: 12, type: "application/pdf", sha256: "a" }],
        }}
      />,
      { ...services, resolveFile: async () => "/signed" },
    );
    fireEvent.click(screen.getByText("copy.pdf"));
    expect(open).not.toHaveBeenCalled();
    await waitFor(() => expect(click).toHaveBeenCalledTimes(1));
    expect(click.mock.instances[0]).toMatchObject({ download: "copy.pdf" });
  } finally {
    open.mockRestore();
    click.mockRestore();
  }
});
