import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, InSource } from "../../test/source";
import { AccountEmailSection } from "./AccountEmailSection";
import { screenReaderProblems } from "../../test/a11y";

describe("AccountEmailSection", () => {
  it("shows a pending address and resends its verification email", async () => {
    const f = fakeClient({
      me: { owner_id: "o", role: "member", email: "old@acme.dev", pending_email: "new@acme.dev" },
      "email-verify-resend": {},
    });
    await render(
      <InSource client={f.client}>
        <AccountEmailSection />
      </InSource>,
    );
    expect(await screen.findByText("new@acme.dev")).toBeTruthy();
    expect(screen.getByText(/Waiting for you to verify it/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Resend email" }));
    expect(await screen.findByText("Verification email sent. Check your inbox.")).toBeTruthy();
    expect(f.call).toHaveBeenCalledWith("email-verify-resend");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("shows nothing without a pending address", async () => {
    const f = fakeClient({ me: { owner_id: "o", role: "member", email: "old@acme.dev" } });
    await render(
      <InSource client={f.client}>
        <AccountEmailSection />
      </InSource>,
    );
    await waitFor(() => expect(f.call).toHaveBeenCalledWith("me"));
    expect(screen.queryByRole("header", { name: "Email" })).toBeNull();
  });
});
