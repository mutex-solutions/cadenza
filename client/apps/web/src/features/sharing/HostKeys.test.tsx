import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { S } from "@cadenza/strings";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { HostKeys } from "./HostKeys.tsx";

describe("HostKeys", () => {
  it("lists the sources that publish here and disconnects one after asking", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/host-keys": () => ({ body: { keys: [{ id: "hk1", label: "vm2", created_at: 0 }] } }),
      "DELETE /api/v1/host-keys/hk1": () => ({ body: {} }),
    });
    renderWith(<HostKeys name="Cadenza Hosted" />, services);
    expect(((await screen.findByLabelText("Name of vm2")) as HTMLInputElement).value).toBe("vm2");
    expect(screen.queryByText(/Make a host key/)).toBeNull();
    expect(screen.getByText(/Name each/).textContent).toContain(S.sharing.connectionActions);
    fireEvent.click(screen.getByRole("button", { name: "Disconnect vm2" }));
    const ask = screen.getByRole("dialog", { name: "Disconnect vm2?" });
    expect(ask.textContent).toContain("This connection will no longer let the source publish or send copies.");
    expect(f.of("DELETE", "/api/v1/host-keys/hk1")).toHaveLength(0);
    fireEvent.click(within(ask).getByRole("button", { name: "Disconnect" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/host-keys/hk1")).toHaveLength(1));
  });

  it("renames a source, and one that came with no name can be named", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/host-keys": () => ({
        body: {
          keys: [
            { id: "hk1", label: "A Cadenza server", created_at: 0 },
            { id: "hk2", label: "", created_at: 0 },
          ],
        },
      }),
      "POST /api/v1/host-keys/hk1": () => ({ body: { id: "hk1", label: "Office server", created_at: 0 } }),
    });
    renderWith(<HostKeys name="Cadenza Hosted" />, services);
    const name = (await screen.findByLabelText("Name of A Cadenza server")) as HTMLInputElement;
    fireEvent.change(name, { target: { value: "  Office server " } });
    fireEvent.blur(name);
    await waitFor(() => expect(f.of("POST", "/api/v1/host-keys/hk1")[0]?.body).toEqual({ label: "Office server" }));
    await waitFor(() => expect(name.value).toBe("Office server"));
    expect(await screen.findByText("Name saved")).toBeTruthy();
    // Emptying a name puts the old one back instead of saving nothing.
    fireEvent.change(name, { target: { value: " " } });
    fireEvent.blur(name);
    expect(f.of("POST", "/api/v1/host-keys/hk1")).toHaveLength(1);
    expect(screen.getByRole("alert").textContent).toMatch(/^Enter a name\. It is still called /);
    expect((screen.getByLabelText("Name of this source") as HTMLInputElement).placeholder).toBe("Name this source");
  });

  it("shows nothing when no source publishes here", async () => {
    const { services } = makeServices({ "GET /api/v1/host-keys": () => ({ body: { keys: [] } }) });
    const { container } = renderWith(<HostKeys name="Cadenza Hosted" />, services);
    await waitFor(() => expect(container.textContent).toBe(""));
  });
});
