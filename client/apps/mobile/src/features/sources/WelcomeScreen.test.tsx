import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Linking } from "react-native";
import { PRIVACY_URL } from "../../lib/privacy";
import { WelcomeScreen } from "./WelcomeScreen";
import { screenReaderProblems } from "../../test/a11y";

describe("WelcomeScreen", () => {
  it("shows the mark, the pitch, two option cards and Do it later, each doing its own thing", async () => {
    const on = { onConnect: jest.fn(), onHosted: jest.fn(), onLater: jest.fn() };
    await render(<WelcomeScreen {...on} />);
    expect(screen.getByRole("image", { name: "Cadenza" })).toBeTruthy();
    expect(screen.getByText("Read what your agents make, and answer when they ask.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: /^Connect your server/ }));
    await fireEvent.press(screen.getByRole("button", { name: /^Sign in to Cadenza Hosted/ }));
    await fireEvent.press(screen.getByRole("button", { name: "Do it later" }));
    expect(on.onConnect).toHaveBeenCalledTimes(1);
    expect(on.onHosted).toHaveBeenCalledTimes(1);
    expect(on.onLater).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("opens the privacy policy before anyone signs in", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await render(<WelcomeScreen onConnect={() => undefined} onHosted={() => undefined} onLater={() => undefined} />);
    await fireEvent.press(screen.getByRole("button", { name: "Privacy policy" }));
    expect(open).toHaveBeenCalledWith(PRIVACY_URL);
    open.mockRestore();
  });

  it("shows the hosted option busy and an error under the cards", async () => {
    await render(<WelcomeScreen onConnect={() => undefined} onHosted={() => undefined} onLater={() => undefined} busy error="Offline" />);
    expect(screen.getByTestId("welcome-hosted").props.accessibilityState).toMatchObject({ busy: true });
    expect(screen.getByTestId("welcome-connect").props.accessibilityState).toMatchObject({ disabled: true });
    expect(screen.getByText("Offline")).toBeTruthy();
  });
});
