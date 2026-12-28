import { fireEvent, screen, waitFor } from "@testing-library/react";
import { it, expect, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { ReplyItem } from "./ReplyItem.tsx";

it("keeps the pin next to what the reply is, not in the library row's columns", () => {
  const { services } = makeServices({});
  const { container } = renderWith(
    <ReplyItem marker="1" reply={{ id: "r", thread: "t", kind: "comment", delivered: false, created_at: 1 }} />,
    services,
  );
  const head = container.querySelector(".marker-label")!.parentElement!;
  expect(head.classList.contains("row")).toBe(false);
  expect(head.querySelector(".marker-label")!.nextElementSibling?.textContent).toBe("Comment");
});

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

it("names the file that can't be opened", async () => {
  const { services } = makeServices({});
  const file = (name: string) => ({ name, size: 12, type: "application/pdf", sha256: name });
  const reply = { id: "r", thread: "t", kind: "note", delivered: false, created_at: 1, files: [file("a.pdf"), file("b.pdf")] };
  renderWith(<ReplyItem reply={reply} />, { ...services, resolveFile: () => Promise.reject(new Error("gone")) });
  fireEvent.click(screen.getByRole("button", { name: "b.pdf" }));
  expect((await screen.findByRole("alert")).textContent).toBe("b.pdf can't be opened right now. Try again later.");
});

it("names the page a pin is on, and shows that part when its place is pressed", () => {
  const { services } = makeServices({});
  const onShow = vi.fn();
  const data = {
    slots: [{ name: "rules", label: "Sharing / Link rules", heading: "Link rules" }],
    pages: [{ id: "sharing", title: "Sharing", slots: ["rules"] }],
  };
  renderWith(
    <ReplyItem
      marker="1"
      onShow={onShow}
      post={{ id: "p", seq: 1, title: "x", created_at: 0, attachments: [{ index: 0, template: "@pages", data }] }}
      reply={{ id: "r", thread: "t", kind: "comment", delivered: false, created_at: 1, spot: { attachment: 0, block: "rules" } }}
    />,
    services,
  );
  fireEvent.click(screen.getByRole("button", { name: "on Link rules, page Sharing" }));
  expect(onShow).toHaveBeenCalledOnce();
});

it("shows a reply whose labels or kind are not the words they should be", () => {
  const { services } = makeServices({});
  const labels = [{ toString: null }, "Login", 3, null, "Pay"];
  const { container } = renderWith(
    <>
      <ReplyItem reply={{ id: "r", thread: "t", kind: "sketch", delivered: false, created_at: 1, extra: { labels } }} />
      <ReplyItem reply={{ id: "s", thread: "t", kind: "__proto__", delivered: false, created_at: 1, extra: { labels: [{}] } }} />
    </>,
    services,
  );
  expect(container.querySelector("#reply-r")!.textContent).toContain("Labels: Login, Pay");
  expect(container.querySelector("#reply-s")!.textContent).toContain("__proto__");
  expect(container.querySelector("#reply-s")!.textContent).not.toContain("Labels");
});
