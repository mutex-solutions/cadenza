import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { DeleteDialog } from "./DeleteDialog.tsx";

const show = (onDelete: (withCopies: boolean) => Promise<void>) =>
  renderWith(
    <DeleteDialog title="Plan" onClose={() => {}} onDelete={onDelete} />,
    makeServices({ "GET /api/v1/version": () => ({ body: { features } }) }).services,
  );
let features: string[] | undefined;
beforeEach(() => {
  features = ["delete-with-copies"];
});
const copies = () => screen.getByRole<HTMLInputElement>("checkbox", { name: "Also remove the copies" });
const press = () => fireEvent.click(screen.getByRole("button", { name: "Delete" }));

describe("DeleteDialog", () => {
  it("says that copies stay, and leaves them alone unless asked", async () => {
    const onDelete = vi.fn(async () => {});
    show(onDelete);
    expect(
      screen.getByText(/Copies you published or sent stay too, unless you remove them here or later in Settings → Sharing\./),
    ).toBeTruthy();
    expect(copies().checked).toBe(false);
    press();
    await waitFor(() => expect(onDelete).toHaveBeenCalledWith(false));
  });

  it("removes the copies too when asked, and keeps the choice when it fails", async () => {
    const onDelete = vi.fn(() => Promise.reject(new Error("the link was not removed")));
    show(onDelete);
    await waitFor(() => expect(copies().disabled).toBe(false));
    fireEvent.click(copies());
    press();
    expect(await screen.findByText(/the link was not removed/i)).toBeTruthy();
    expect(onDelete).toHaveBeenCalledWith(true);
    expect(copies().checked).toBe(true);
  });

  it("offers no removing of copies on a server that can't, and says where to", async () => {
    features = undefined;
    const onDelete = vi.fn(async () => {});
    show(onDelete);
    expect(copies().disabled).toBe(true);
    await waitFor(() => expect(screen.queryByRole("checkbox")).toBeNull());
    expect(screen.getByText(/stay too, unless you remove them in Settings → Sharing\./)).toBeTruthy();
    press();
    await waitFor(() => expect(onDelete).toHaveBeenCalledWith(false));
  });
});
