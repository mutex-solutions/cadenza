import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { PublicCopiesSection } from "./PublicCopiesSection";

const HOST = {
  id: "h1",
  name: "Mutex share",
  url: "https://share.mutex.test",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};

describe("PublicCopiesSection", () => {
  it("lists share hosts, lets agents publish, removes one, and adds one with a key", async () => {
    const { client, call } = fakeClient({
      "share-hosts": { hosts: [HOST] },
      "share-host-set": HOST,
      "share-host-remove": undefined,
      "share-host-add": HOST,
    });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Public copies" />
        </InSource>
      </Wrapper>,
    );
    expect(screen.getByRole("switch", { name: "Keep new public copies in sync" })).toBeTruthy();
    await fireEvent.press(await screen.findByRole("switch", { name: "Agents may publish to Mutex share" }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h1" }, body: { agents_may_publish: true } }));
    await fireEvent.press(screen.getByRole("button", { name: "Remove Mutex share" }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("share-host-remove", { params: { id: "h1" } }));
    await fireEvent.press(screen.getByTestId("add-share-host"));
    await fireEvent.changeText(screen.getByTestId("host-name"), "Work");
    await fireEvent.changeText(screen.getByTestId("host-url"), "https://cz.work.test");
    await fireEvent.changeText(screen.getByTestId("host-key"), "hk_1");
    await fireEvent.press(screen.getByTestId("host-add"));
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith("share-host-add", { body: { name: "Work", url: "https://cz.work.test", key: "hk_1" } }),
    );
    expect(shell.toast).toHaveBeenCalledWith("Added Work. Share now offers it");
  });
});
