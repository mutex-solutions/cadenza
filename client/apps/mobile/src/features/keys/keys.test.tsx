import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { askVersion, heardFeatures, readVersion } from "@cadenza/app-state";
import { askKeys } from "@cadenza/app-state/keys/switch";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { useServerInfo } from "../settings/useServerInfo";
import { KeysScreen } from "./KeysScreen";
import { screenOfKeyTap } from "./push";
import { useKeysRow } from "./useKeysRow";

const KeysRow = () => useKeysRow();
const https = "https://cadenza.example.com";
const on = { version: { features: ["agent-keys"] } };

async function show(what: "row" | "screen", features: string[] | undefined, serverUrl = https) {
  const { client, call } = fakeClient({ version: { features } });
  if (what === "row") heardFeatures(client, features);
  const { Wrapper, shell } = shellOf([]);
  const onBack = jest.fn();
  await render(
    <Wrapper>
      <InSource client={client} serverUrl={serverUrl}>
        {what === "row" ? <KeysRow /> : <KeysScreen onBack={onBack} />}
      </InSource>
    </Wrapper>,
  );
  await act(async () => undefined);
  return { shell, onBack, call, client };
}

describe("keys for agents on the phone", () => {
  it.each<[string, string[] | undefined, string]>([
    ["has them switched off", ["share"], https],
    ["is an older one", undefined, https],
    ["has no HTTPS", ["agent-keys"], "http://cadenza.example.com"],
  ])("have no row, and an open screen closes, when the server %s", async (_name, features, url) => {
    const row = await show("row", features, url);
    expect(screen.queryByText(/key/i)).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
    // The row asks nothing by itself.
    expect(row.call).not.toHaveBeenCalled();
    const page = await show("screen", features, url);
    expect(screen.queryByTestId("agent-keys")).toBeNull();
    expect(page.onBack).toHaveBeenCalledTimes(1);
  });

  it("drops the row when a replacement source answers 404", async () => {
    function Row() {
      return useServerInfo() ? <KeysRow /> : null;
    }
    const { Wrapper } = shellOf([]);
    const page = (url: string, version: unknown) => (
      <Wrapper>
        <InSource client={fakeClient({ version }).client} serverUrl={url} sourceId={url}>
          <Row />
        </InSource>
      </Wrapper>
    );
    const view = await render(page(https, on.version));
    expect(await screen.findByRole("button", { name: /Keys for agents/ })).toBeTruthy();
    await view.rerender(page("https://other.example.com", new Error("404")));
    expect(screen.queryAllByRole("button", { name: /Keys for agents/ }).length).toBe(0);
  });

  it("does not show a stale offer of keys when the account answers last", async () => {
    function Row() {
      return useServerInfo() ? <KeysRow /> : null;
    }
    let finish!: () => void;
    const me = new Promise<void>((done) => (finish = done));
    let features = ["agent-keys"];
    const { client } = fakeClient({ version: () => ({ features }), me });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client} serverUrl={https}>
          <Row />
        </InSource>
      </Wrapper>,
    );
    features = [];
    await act(async () => {
      await askVersion(client);
      finish();
    });
    expect(screen.queryAllByRole("button", { name: /Keys for agents/ })).toHaveLength(0);
  });

  it("shows nothing of the last source's while another one hasn't answered yet", async () => {
    function Row() {
      return useServerInfo() ? <KeysRow /> : null;
    }
    const { Wrapper } = shellOf([]);
    const page = (url: string, version: unknown) => (
      <Wrapper>
        <InSource client={fakeClient({ version }).client} serverUrl={url} sourceId={url}>
          <Row />
        </InSource>
      </Wrapper>
    );
    const view = await render(page(https, on.version));
    expect(await screen.findByRole("button", { name: /Keys for agents/ })).toBeTruthy();
    await view.rerender(page("https://other.example.com", () => new Promise(() => undefined)));
    await act(async () => undefined);
    expect(screen.queryAllByRole("button", { name: /Keys for agents/ }).length).toBe(0);
  });

  it("open from their row where the server offers them", async () => {
    const { shell, client } = await show("row", ["agent-keys"]);
    await fireEvent.press(await screen.findByRole("button", { name: /Keys for agents/ }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "agent-keys", source: "home", client } });
  });

  it("show both views where the server offers them", async () => {
    const { onBack } = await show("screen", ["agent-keys"]);
    expect(await screen.findByTestId("agent-keys")).toBeTruthy();
    await fireEvent.press(screen.getByRole("tab", { name: "History" }));
    expect(onBack).not.toHaveBeenCalled();
  });

  it.each<[string, string[], string[], number]>([
    ["closes when a newer answer took the keys back", ["agent-keys"], [], 0],
    ["stays when a newer answer offers them again", [], ["agent-keys"], 1],
  ])("an open screen %s while its own question was under way", async (_name, late, newer, shown) => {
    let release!: () => void;
    const waits = new Promise<void>((done) => (release = done));
    let asked = 0;
    const { client } = fakeClient({ version: async () => (asked++ ? { features: newer } : waits.then(() => ({ features: late }))) });
    const { Wrapper } = shellOf([]);
    const onBack = jest.fn();
    await render(
      <Wrapper>
        <InSource client={client} serverUrl={https}>
          <KeysScreen onBack={onBack} />
        </InSource>
      </Wrapper>,
    );
    await act(async () => {
      await readVersion(client);
      release();
    });
    expect(screen.queryAllByTestId("agent-keys")).toHaveLength(shown);
    expect(onBack).toHaveBeenCalledTimes(1 - shown);
  });

  it("open a tapped request only where the server offers them at that moment", async () => {
    const source = { id: "home", url: https };
    const { client } = fakeClient(on);
    const tap = async (at: typeof source, of: typeof client) => {
      await askKeys(of);
      return screenOfKeyTap(at, of, "kr_1");
    };
    expect(await tap(source, client)).toEqual({ name: "agent-keys", source: "home", client, request: "kr_1" });
    expect(await tap(source, fakeClient({}).client)).toBeNull();
    expect(await tap(source, fakeClient({ version: new Error("404") }).client)).toBeNull();
    expect(await tap({ ...source, url: "http://cadenza.example.com" }, fakeClient(on).client)).toBeNull();
  });
});
