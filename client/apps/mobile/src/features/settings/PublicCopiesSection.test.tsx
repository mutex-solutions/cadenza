import { describe, expect, it } from "@jest/globals";
import { ApiError } from "@cadenza/app-transport";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { PublicCopiesSection } from "./PublicCopiesSection";
import { screenReaderProblems } from "../../test/a11y";

const HOST = {
  id: "h1",
  name: "Mutex share",
  url: "https://share.mutex.test",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};

const PENDING = { id: "cs_1", code: "KQ7-4XM", confirm_url: "https://cz.work.test/connect?code=KQ7-4XM", expires: 0, status: "pending" };

describe("PublicCopiesSection", () => {
  it("lists share hosts, lets agents publish, removes one, and connects one by code", async () => {
    let confirmed = false;
    const { client, call } = fakeClient({
      "share-hosts": { hosts: [HOST] },
      "share-host-set": HOST,
      "share-host-remove": undefined,
      "connection-start": PENDING,
      // The code is on the screen only until the other server says yes.
      "connection-status": () => ({ ...PENDING, ...(confirmed && { status: "connected", host_id: "h2" }) }),
    });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Public copies" source="Home" pollMs={5} />
        </InSource>
      </Wrapper>,
    );
    const keeps = () =>
      screen.getByRole("switch", { name: /^Keep new public pages up to date/ }).props.accessibilityState.checked as boolean;
    const before = keeps();
    await fireEvent.press(screen.getByText("Keep new public pages up to date"));
    expect(keeps()).toBe(!before);
    expect(screen.getByText("Home publishes to")).toBeTruthy();
    expect(screen.getByText(/so Home stays private/)).toBeTruthy();
    await fireEvent.press(await screen.findByRole("switch", { name: /^Agents can publish to Mutex share/ }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h1" }, body: { agents_may_publish: true } }));
    await fireEvent.press(screen.getByRole("button", { name: "Remove Mutex share" }));
    expect(await screen.findByText("Remove Mutex share?")).toBeTruthy();
    expect(screen.getByText("Home stops publishing there.")).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("share-host-remove", expect.anything());
    await fireEvent.press(screen.getByTestId("confirm-cancel"));
    expect(call).not.toHaveBeenCalledWith("share-host-remove", expect.anything());
    await fireEvent.press(screen.getByRole("button", { name: "Remove Mutex share" }));
    await fireEvent.press(await screen.findByTestId("confirm-action"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("share-host-remove", { params: { id: "h1" } }));
    await fireEvent.press(screen.getByTestId("add-share-host"));
    await fireEvent.changeText(screen.getByTestId("host-url"), "https://cz.work.test");
    await fireEvent.press(screen.getByTestId("host-add"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("connection-start", { body: { url: "https://cz.work.test" } }));
    expect(await screen.findByText(/confirm code KQ7-4XM/)).toBeTruthy();
    confirmed = true;
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Connected. Share now offers it"));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says a source disconnected this one, and still removes it", async () => {
    const { client } = fakeClient({ "share-hosts": { hosts: [{ ...HOST, disconnected: true }] } });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Public copies" source="Home" />
        </InSource>
      </Wrapper>,
    );
    expect(await screen.findByText(/^Mutex share disconnected Home, so nothing goes there any more/)).toBeTruthy();
    expect(screen.queryByRole("switch", { name: /^Agents can publish to Mutex share/ })).toBeNull();
    expect(screen.getByRole("button", { name: "Remove Mutex share" })).toBeTruthy();
  });

  it("renames a share host", async () => {
    const { client, call } = fakeClient({ "share-hosts": { hosts: [HOST] }, "share-host-set": { ...HOST, name: "Work share" } });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Public copies" source="Home" />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(await screen.findByRole("button", { name: "Rename Mutex share" }));
    expect(screen.getByTestId("host-name").props.value).toBe("Mutex share");
    expect(screen.getByTestId("host-name-save").props.accessibilityState).toMatchObject({ disabled: true });
    await fireEvent.changeText(screen.getByTestId("host-name"), " Work share ");
    await fireEvent.press(screen.getByTestId("host-name-save"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h1" }, body: { name: "Work share" } }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Renamed"));
  });

  it("offers Cadenza Hosted unless the server turned it off", async () => {
    const { client } = fakeClient({ "share-hosts": { hosts: [] } });
    const { Wrapper } = shellOf([]);
    const view = await render(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Public copies" source="Home" />
        </InSource>
      </Wrapper>,
    );
    expect(screen.getByTestId("connect-hosted")).toBeTruthy();
    await view.rerender(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Public copies" source="Home" hosted={false} />
        </InSource>
      </Wrapper>,
    );
    expect(screen.queryByTestId("connect-hosted")).toBeNull();
  });

  it("never offers Cadenza Hosted on Cadenza Hosted itself", async () => {
    const { client } = fakeClient({ "share-hosts": { hosts: [] } });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client} serverUrl="https://cadenza.mutex.solutions">
          <PublicCopiesSection title="Public copies" source="Cadenza Hosted" publicMode />
        </InSource>
      </Wrapper>,
    );
    expect(screen.getByTestId("add-share-host")).toBeTruthy();
    expect(screen.queryByTestId("connect-hosted")).toBeNull();
  });

  it("offers only to start again when a connection can't finish", async () => {
    const { client, call } = fakeClient({
      "share-hosts": { hosts: [] },
      "connection-start": PENDING,
      "connection-status": new ApiError("conflict", "connecting to share.mutex.test did not finish", 409, "start connecting again"),
    });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Public copies" source="Home" pollMs={5} />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(screen.getByTestId("connect-hosted"));
    const again = await screen.findByTestId("connect-again");
    expect(screen.getByText(/did not finish/)).toBeTruthy();
    expect(screen.queryByText(/KQ7-4XM/)).toBeNull();
    await fireEvent.press(again);
    await waitFor(() => expect(screen.queryByTestId("connect-again")).toBeNull());
    expect(call.mock.calls.filter(([name]) => name === "connection-status")).toHaveLength(1);
  });
});
