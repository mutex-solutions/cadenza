import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { ChangeEmailSheet } from "./ChangeEmailSheet";

async function show(answer: unknown) {
  const { client, call } = fakeClient({ "email-address": answer });
  const { Wrapper, sources, shell } = shellOf([]);
  const onClose = jest.fn();
  const onSent = jest.fn();
  await render(
    <Wrapper>
      <InSource client={client}>
        <ChangeEmailSheet title="Change email" visible onClose={onClose} onSent={onSent} />
      </InSource>
    </Wrapper>,
  );
  return { call, onClose, onSent, sources, nav: shell.nav };
}

describe("ChangeEmailSheet", () => {
  it("refuses half an address, then sends the link to a whole one", async () => {
    const { call, onSent } = await show({});
    await fireEvent.changeText(screen.getByLabelText("New email"), "nope");
    await fireEvent.press(screen.getByRole("button", { name: "Send link" }));
    expect(screen.getByText("Enter an email like you@acme.dev")).toBeTruthy();
    expect(call).not.toHaveBeenCalled();

    await fireEvent.changeText(screen.getByLabelText("New email"), " new@acme.dev ");
    await fireEvent.press(screen.getByRole("button", { name: "Send link" }));
    await waitFor(() => expect(onSent).toHaveBeenCalledWith("new@acme.dev"));
    expect(call).toHaveBeenCalledWith("email-address", { body: { email: "new@acme.dev" } });
    expect(screen.queryByText("Enter an email like you@acme.dev")).toBeNull();
  });

  it("is a sheet of the settings: Cancel closes it, and nothing is sent", async () => {
    const { call, onClose } = await show({});
    expect(screen.queryByTestId("sheet-close")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(call).not.toHaveBeenCalled();
  });

  it("offers to sign in again when the sign-in is too old", async () => {
    const { onClose, onSent, sources, nav } = await show(new ApiError("forbidden", "this needs a sign-in from the last 10 minutes", 403));
    expect(screen.queryByRole("button", { name: "Sign in again" })).toBeNull();
    await fireEvent.changeText(screen.getByLabelText("New email"), "new@acme.dev");
    await fireEvent.press(screen.getByRole("button", { name: "Send link" }));
    expect(await screen.findByText("To change your email, sign in again first.")).toBeTruthy();
    expect(onSent).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in again" }));
    await waitFor(() => expect(nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-settings", source: "home" } }));
    expect(sources.signOut).toHaveBeenCalledWith("home", true);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("says what the server said when it can't send email", async () => {
    await show(new ApiError("unavailable", "this server can't send email", 503));
    await fireEvent.changeText(screen.getByLabelText("New email"), "new@acme.dev");
    await fireEvent.press(screen.getByRole("button", { name: "Send link" }));
    expect(await screen.findByText(/can't send email/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign in again" })).toBeNull();
  });
});
