import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { unsent } from "../../lib/unsent";
import { noteMocks } from "../../test/noteMocks";
import { DeleteAccountSheet, needsFreshSignIn } from "./DeleteAccountSheet";

jest.mock("../note/notes", () => jest.requireActual<typeof import("../../test/noteMocks")>("../../test/noteMocks").notesModule);

it("counts answers and notes before deletion and checks again on confirmation", async () => {
  unsent.keep("home", "q_1", { note: "Monday" });
  try {
    await noteMocks.notes.of("home").put({ key: "n1", text: { title: "Idea", body: "draft", files: [] }, updatedAt: 1, unsent: true });
    const { input, call } = await show();
    expect(screen.getByText("Not sent yet: 1 answer and text in 1 note. Deleting your account deletes them from this phone.")).toBeTruthy();
    await fireEvent.changeText(input, "alex@acme.dev");
    unsent.keep("home", "q_2", { note: "Tuesday" });
    await fireEvent.press(screen.getByTestId("delete-go"));
    expect(screen.getByText(/Not sent yet: 2 answers/)).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("account-delete", expect.anything());
  } finally {
    await unsent.forget("home");
    noteMocks.reset();
  }
});

const message = "deleting your account requires a sign-in from the last 10 minutes";
const stale = new ApiError("forbidden", message, 403);

describe("needsFreshSignIn", () => {
  it("requires an API error with both status 403 and the recent sign-in message", () => {
    expect(needsFreshSignIn(stale)).toBe(true);
    expect(needsFreshSignIn(new ApiError("forbidden", "account deletion is disabled", 403))).toBe(false);
    expect(needsFreshSignIn(new ApiError("unauthorized", message, 401))).toBe(false);
    expect(needsFreshSignIn({ message, status: 403 })).toBe(false);
  });
});

async function show(error?: ApiError) {
  const { client, call } = fakeClient({ me: { owner_id: "o", email: "alex@acme.dev" }, "account-delete": error });
  const { Wrapper, sources, shell } = shellOf([]);
  const onClose = jest.fn();
  await render(
    <Wrapper>
      <InSource client={client}>
        <DeleteAccountSheet visible onClose={onClose} onExport={jest.fn()} />
      </InSource>
    </Wrapper>,
  );
  const input = await screen.findByLabelText("Type alex@acme.dev to confirm");
  return { input, call, onClose, sources, nav: shell.nav };
}

describe("DeleteAccountSheet", () => {
  it("says that the export opens in the browser and leaves out notes on this phone only", async () => {
    await show();
    expect(screen.getByRole("button", { name: "Open export in browser" })).toBeTruthy();
    expect(screen.getByText("Export first. Notes saved only on this phone aren't included.")).toBeTruthy();
  });

  it("is a sheet of the settings, with a question short enough for large text", async () => {
    const { onClose } = await show();
    expect(screen.getByRole("header", { name: "Delete account?" }).props.numberOfLines).toBeUndefined();
    expect(screen.queryByTestId("sheet-close")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("requires a matching email ignoring case, deletes the account and returns to the library without the source", async () => {
    const { input, call, onClose, sources, nav } = await show();
    expect(screen.getByRole("button", { name: "Delete account" })).toBeDisabled();
    await fireEvent.changeText(input, "alex@acme.com");
    expect(screen.getByRole("button", { name: "Delete account" })).toBeDisabled();
    await fireEvent.changeText(input, " Alex@ACME.dev ");
    await fireEvent.press(screen.getByRole("button", { name: "Delete account" }));
    expect(call).toHaveBeenCalledWith("account-delete", { body: { confirm: "Alex@ACME.dev" } });
    await waitFor(() => expect(nav).toHaveBeenCalledWith({ type: "reset", screen: { name: "library" } }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(sources.remove).toHaveBeenCalledWith("home");
  });

  it("offers to sign in again after a stale sign-in and keeps the source", async () => {
    const { input, onClose, sources, nav } = await show(stale);
    expect(screen.queryByRole("button", { name: "Sign in again" })).toBeNull();
    await fireEvent.changeText(input, "alex@acme.dev");
    await fireEvent.press(screen.getByRole("button", { name: "Delete account" }));
    const again = await screen.findByRole("button", { name: "Sign in again" });
    expect(sources.signOut).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
    await fireEvent.press(again);
    await waitFor(() => expect(nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-settings", source: "home" } }));
    expect(sources.signOut).toHaveBeenCalledWith("home", true);
    expect(sources.remove).not.toHaveBeenCalled();
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
