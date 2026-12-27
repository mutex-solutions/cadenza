import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith, thread } from "../../app/test/helpers.tsx";
import { ArtifactDialogs } from "./ArtifactDialogs.tsx";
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
  it("warns of people and share links only when there are any", async () => {
    const { services } = makeServices({ "GET /api/v1/version": () => ({ body: { features } }) });
    const withPeople = renderWith(
      <DeleteDialog title="Plan" people={1} links={1} onClose={() => {}} onDelete={vi.fn(async () => {})} />,
      services,
    );
    expect(withPeople.getByText(/People lose access and share links stop working\. Undo won't bring those back\./)).toBeTruthy();
    withPeople.unmount();
    renderWith(<DeleteDialog title="Plan" onClose={() => {}} onDelete={vi.fn(async () => {})} />, services);
    expect(screen.queryByText(/People lose access and share links stop working/)).toBeNull();
  });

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
    const onDelete = vi.fn(() => Promise.reject(new PlainError("the link was not removed")));
    show(onDelete);
    await waitFor(() => expect(copies().disabled).toBe(false));
    fireEvent.click(copies());
    press();
    expect(await screen.findByText(/the link was not removed/i)).toBeTruthy();
    expect(onDelete).toHaveBeenCalledWith(true);
    expect(copies().checked).toBe(true);
  });

  it("shows partial removal and refreshes the library while the dialog stays open", async () => {
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { features } }),
      "POST /api/v1/artifacts/t_1/delete-with-copies": () => ({
        status: 503,
        body: {
          error: {
            kind: "unavailable",
            message: "Could not reach “Team site”. The artifact was not deleted. Already removed: the public page on “Studio”.",
            fix: "try again when “Team site” answers",
          },
        },
      }),
    });
    const changed = vi.spyOn(services.library, "changed").mockImplementation(() => {});
    const onClose = vi.fn();
    renderWith(
      <ArtifactDialogs
        open="delete"
        onOpen={vi.fn()}
        onClose={onClose}
        thread={thread("t_1", { title: "Plan" })}
        posts={[]}
        access={{ level: 2, requests: [], names: { machines: [], sessions: [] }, reload: async () => {} }}
        agent=""
        notify={{ changed: vi.fn(), done: vi.fn() }}
      />,
      services,
    );
    await waitFor(() => expect(copies().disabled).toBe(false));
    fireEvent.click(copies());
    press();
    expect(await screen.findByText(/already removed: the public page on “Studio”/i)).toBeTruthy();
    expect(screen.getByText("Try again when “Team site” answers.")).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
    expect(copies().checked).toBe(true);
    expect(changed).toHaveBeenCalled();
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
