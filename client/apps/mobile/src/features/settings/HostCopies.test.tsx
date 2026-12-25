import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { fakeClient, InSource } from "../../test/source";
import { shellOf } from "../../test/shellSources";
import { tap, withClock } from "../../test/tap";
import { HostCopies } from "./HostCopies";

const COPY: SentCopy = {
  id: "sc1",
  artifact_id: "t_1",
  title: "Plan",
  audience: "public",
  host_id: "h1",
  host: "Mutex",
  link: "https://mutex.test/p/x",
  version: 1,
  behind: 0,
  sync: "manual",
  state: "public",
  created_at: 0,
  updated_at: 0,
};
const HOST: ShareHost = {
  id: "h1",
  name: "Mutex",
  url: "https://mutex.test",
  agents_may_publish: false,
  publishes: true,
  copies: [COPY],
  created_at: 0,
};

describe("HostCopies", () => {
  it("lists the copies on a source and removes one after asking", async () => {
    const { client, call } = fakeClient({ "copy-remove": undefined });
    const { Wrapper } = shellOf([]);
    const changed = jest.fn();
    await render(
      <Wrapper>
        <InSource client={client}>
          <HostCopies host={HOST} onChanged={changed} />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(screen.getByRole("button", { name: "Copies on Mutex" }));
    expect(screen.getByText("https://mutex.test/p/x")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove the copy of Plan" }));
    expect(screen.getByText(/Remove the copy of “Plan” from Mutex\? The link stops working\./)).toBeTruthy();
    expect(call).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("host-copy-remove"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("copy-remove", { params: { id: "sc1" } }));
    await waitFor(() => expect(changed).toHaveBeenCalled());
  });

  it("asks before it removes a copy also after a double tap on Remove", () =>
    withClock(async (later) => {
      const { client, call } = fakeClient({ "copy-remove": undefined });
      const { Wrapper } = shellOf([]);
      await render(
        <Wrapper>
          <InSource client={client}>
            <HostCopies host={HOST} onChanged={() => undefined} />
          </InSource>
        </Wrapper>,
      );
      await tap(screen.getByRole("button", { name: "Copies on Mutex" }));
      later(1000);
      await tap(screen.getByRole("button", { name: "Remove the copy of Plan" }));
      later(200);
      await tap(screen.getByTestId("host-copy-remove"));
      expect(call).not.toHaveBeenCalled();
      later(500);
      await tap(screen.getByTestId("host-copy-remove"));
      await waitFor(() => expect(call).toHaveBeenCalledWith("copy-remove", { params: { id: "sc1" } }));
    }));

  it("says that a copy was not confirmed", async () => {
    const { client } = fakeClient({});
    const { Wrapper } = shellOf([]);
    const lost: SentCopy = { ...COPY, link: undefined, state: "unconfirmed" };
    await render(
      <Wrapper>
        <InSource client={client}>
          <HostCopies host={{ ...HOST, copies: [lost] }} onChanged={jest.fn()} />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(screen.getByRole("button", { name: "Copies on Mutex" }));
    expect(screen.getByText("Public link on Mutex · not confirmed")).toBeTruthy();
  });
});
