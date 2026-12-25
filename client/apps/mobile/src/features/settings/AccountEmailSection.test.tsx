import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { AppState } from "react-native";
import { ApiError } from "@cadenza/app-transport";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { AccountEmailSection } from "./AccountEmailSection";
import { screenReaderProblems } from "../../test/a11y";

async function show(answers: Record<string, unknown>, canChange = true) {
  const f = fakeClient(answers);
  const { Wrapper, sources, shell } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={f.client}>
        <AccountEmailSection canChange={canChange} />
      </InSource>
    </Wrapper>,
  );
  return { ...f, sources, nav: shell.nav };
}

const stale = new ApiError("forbidden", "this needs a sign-in from the last 10 minutes", 403);

afterEach(() => {
  jest.restoreAllMocks();
});

describe("AccountEmailSection", () => {
  it("shows a pending address and resends its verification email", async () => {
    const f = await show({
      me: { owner_id: "o", role: "member", email: "old@acme.dev", pending_email: "new@acme.dev" },
      "email-verify-resend": {},
    });
    expect(await screen.findByText("Waiting for you to verify new@acme.dev")).toBeTruthy();
    expect(screen.getByText("Check your inbox for the link. Until then, use old@acme.dev.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Resend verification email" }));
    expect((await screen.findByText("Verification email sent to new@acme.dev")).props.accessibilityLiveRegion).toBe("polite");
    expect(f.call).toHaveBeenCalledWith("email-verify-resend");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("changes the email: a link goes to the new address, which then waits to be verified", async () => {
    let me: Record<string, string> = { owner_id: "o", role: "member", email: "old@acme.dev" };
    const f = await show({
      me: () => me,
      "email-address": (o: { body: { email: string } }) => {
        me = o.body.email === me.email ? { ...me, pending_email: "" } : { ...me, pending_email: o.body.email };
        return {};
      },
    });
    expect(await screen.findByText("old@acme.dev")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Change email" }));
    const sheet = within(screen.getByTestId("change-email-sheet"));
    await fireEvent.changeText(sheet.getByLabelText("New email"), " new@acme.dev ");
    await fireEvent.press(sheet.getByRole("button", { name: "Send verification email" }));
    expect(await screen.findByText("Verification email sent to new@acme.dev. Open the link in it to finish.")).toBeTruthy();
    expect(f.call).toHaveBeenCalledWith("email-address", { body: { email: "new@acme.dev" } });
    expect(await screen.findByText("Waiting for you to verify new@acme.dev")).toBeTruthy();

    await fireEvent.press(screen.getByRole("button", { name: /Cancel change/ }));
    expect(await screen.findByText("Change cancelled. Your email stays old@acme.dev.")).toBeTruthy();
    expect(f.call).toHaveBeenCalledWith("email-address", { body: { email: "old@acme.dev" } });
    await waitFor(() => expect(screen.queryByText(/Waiting for you to verify/)).toBeNull());
  });

  it("offers to sign in again when the sign-in is too old to cancel a change", async () => {
    const { sources, nav } = await show({
      me: { owner_id: "o", role: "member", email: "old@acme.dev", pending_email: "new@acme.dev" },
      "email-address": stale,
    });
    await fireEvent.press(await screen.findByRole("button", { name: /Cancel change/ }));
    expect(await screen.findByText("Changing your email needs a sign-in from the last 10 minutes.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in again" }));
    await waitFor(() => expect(nav).toHaveBeenCalledWith({ type: "push", screen: { name: "sources" } }));
    expect(sources.signOut).toHaveBeenCalledWith("home", true);
  });

  it("drops the waiting address once the app is back from opening its link", async () => {
    let wake: (state: string) => void = () => undefined;
    jest.spyOn(AppState, "addEventListener").mockImplementation((_type, handler) => {
      wake = handler as unknown as (state: string) => void;
      return { remove: jest.fn() } as unknown as ReturnType<typeof AppState.addEventListener>;
    });
    let me: Record<string, string> = { owner_id: "o", role: "member", email: "old@acme.dev", pending_email: "new@acme.dev" };
    await show({ me: () => me });
    expect(await screen.findByText("Waiting for you to verify new@acme.dev")).toBeTruthy();
    me = { owner_id: "o", role: "member", email: "new@acme.dev" };
    await act(async () => wake("active"));
    expect(await screen.findByText("new@acme.dev")).toBeTruthy();
    expect(screen.queryByText(/Waiting for you to verify/)).toBeNull();
  });

  it("offers to add an email when the account has none", async () => {
    await show({ me: { owner_id: "o", role: "owner", email: "" } });
    expect(await screen.findByText("No email yet")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Add an email" }));
    expect(within(screen.getByTestId("change-email-sheet")).getByText("Add an email")).toBeTruthy();
  });

  it("shows nothing without a pending address on a server that can't change it", async () => {
    const f = await show({ me: { owner_id: "o", role: "member", email: "old@acme.dev" } }, false);
    await waitFor(() => expect(f.call).toHaveBeenCalledWith("me"));
    expect(screen.queryByRole("header", { name: "Email" })).toBeNull();
  });
});
