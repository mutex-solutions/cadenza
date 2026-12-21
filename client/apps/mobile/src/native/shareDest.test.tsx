import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { Pressable, Text } from "react-native";
import { shareDestKey } from "../lib/storeKeys";
import { secureStore } from "./secureStore";
import { useShareDest } from "./shareDest";

jest.mock("./secureStore", () => {
  const data: Record<string, string> = {};
  return {
    secureStore: {
      getItemAsync: jest.fn(async (k: string) => data[k] ?? null),
      setItemAsync: jest.fn(async (k: string, v: string) => {
        data[k] = v;
      }),
    },
  };
});

function Last({ source }: { source: string }) {
  const [last, remember] = useShareDest(source);
  return (
    <Pressable accessibilityRole="button" onPress={() => remember("cz.work.test")}>
      <Text>{`${source}: ${last || "none"}`}</Text>
    </Pressable>
  );
}

describe("useShareDest", () => {
  it("remembers the place for one source, and keeps what it showed while the sheet is open", async () => {
    const shown = await render(<Last source="home.test:8443" />);
    expect(screen.getByText("home.test:8443: none")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button"));
    await waitFor(() => expect(secureStore.setItemAsync).toHaveBeenCalledWith("cadenza.share.last.home.test_8443", "cz.work.test"));
    expect(screen.getByText("home.test:8443: none")).toBeTruthy();
    // Share opened again starts there; another source knows nothing of it.
    await shown.rerender(<Last key="again" source="home.test:8443" />);
    expect(await screen.findByText("home.test:8443: cz.work.test")).toBeTruthy();
    await shown.rerender(<Last key="other" source="other.test" />);
    await waitFor(() => expect(secureStore.getItemAsync).toHaveBeenLastCalledWith(shareDestKey("other.test")));
    expect(screen.getByText("other.test: none")).toBeTruthy();
  });
});
