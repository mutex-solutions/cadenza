import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, renderInApp } from "../../test/artifact";
import { CreateLink } from "./CreateLink";

const ROW = {
  kind: "create" as const,
  hostId: "h1",
  title: "Publish on Work",
  name: "Work",
  address: "cz.work.test",
  line: "A copy goes to Work (cz.work.test). Anyone with the link can read it.",
  dest: "cz.work.test",
};

describe("CreateLink", () => {
  it("names the place with its address and creates the link there", async () => {
    const client = fakeClient({ "copy-publish": () => ({}) });
    const onDone = jest.fn();
    await renderInApp(<CreateLink id="t1" row={ROW} onDone={onDone} />, { client });
    expect(screen.getByText("Publish on Work")).toBeTruthy();
    expect(screen.getByText("cz.work.test")).toBeTruthy();
    expect(screen.getByText(ROW.line)).toBeTruthy();
    expect(screen.getByText("Publish")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Publish on Work" }));
    await waitFor(() =>
      expect(client.call).toHaveBeenCalledWith("copy-publish", { params: { id: "t1" }, body: { host_id: "h1", sync: false } }),
    );
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  });

  it("says why when it can't", async () => {
    const client = fakeClient({
      "copy-publish": () => {
        throw new PlainError("Work is unreachable");
      },
    });
    const onDone = jest.fn();
    await renderInApp(<CreateLink id="t1" row={ROW} onDone={onDone} />, { client });
    await fireEvent.press(screen.getByTestId("share-create-h1"));
    expect(await screen.findByText(/Work is unreachable/)).toBeTruthy();
    expect(onDone).not.toHaveBeenCalled();
  });
});
