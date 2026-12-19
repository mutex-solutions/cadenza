import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { Pressable } from "react-native";
import { Text } from "../ui/Text";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { secureStore } from "../native/secureStore";
import { useWelcomeChoice } from "./useWelcomeChoice";

jest.mock("../native/secureStore", () => {
  const data = new Map<string, string>();
  return {
    secureStore: {
      getItemAsync: jest.fn(async (k: string) => data.get(k) ?? null),
      setItemAsync: jest.fn(async (k: string, v: string) => void data.set(k, v)),
      deleteItemAsync: jest.fn(async (k: string) => void data.delete(k)),
    },
  };
});

function Probe() {
  const [later, chooseLater] = useWelcomeChoice();
  return (
    <Pressable accessibilityRole="button" onPress={chooseLater}>
      <Text>{later === undefined ? "loading" : later ? "later" : "show"}</Text>
    </Pressable>
  );
}

beforeEach(async () => {
  await secureStore.deleteItemAsync("cadenza.welcome");
});

describe("useWelcomeChoice", () => {
  it("shows the welcome until Do it later, and remembers that choice on this phone", async () => {
    await render(<Probe />);
    expect(await screen.findByText("show")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button"));
    expect(screen.getByText("later")).toBeTruthy();
    expect(secureStore.setItemAsync).toHaveBeenCalledWith("cadenza.welcome", "later");
    // The next launch reads it back.
    await render(<Probe />);
    expect(await screen.findByText("later")).toBeTruthy();
  });
});
