import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AddHostForm } from "./AddHostForm.tsx";
import { host } from "./fixtures.ts";

describe("AddHostForm", () => {
  it("adds a host with its key", async () => {
    const { services, f } = makeServices({ "POST /api/v1/share-hosts": () => ({ body: host() }) });
    const added = vi.fn();
    renderWith(<AddHostForm onAdded={added} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Add a share host" }));
    fireEvent.change(screen.getByLabelText("Address of the share host"), { target: { value: "https://mutex.test" } });
    fireEvent.change(screen.getByLabelText("Host key"), { target: { value: "cz_hk_x" } });
    fireEvent.click(screen.getByRole("button", { name: "Add a share host" }));
    await waitFor(() => expect(added).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/share-hosts")[0]?.body).toEqual({ url: "https://mutex.test", key: "cz_hk_x", name: "" });
  });
});
