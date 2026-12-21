import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { Switch } from "react-native";
import { secureStore } from "./secureStore";
import { syncNewCopiesKey } from "../lib/storeKeys";
import { useSyncNewCopies } from "./syncNewCopies";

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

function Toggle({ source }: { source: string }) {
  const [on, set] = useSyncNewCopies(source);
  return <Switch accessibilityLabel={source} value={on} onValueChange={set} />;
}

describe("useSyncNewCopies", () => {
  it("keeps each source's choice apart, so turning it on for one leaves the others off", async () => {
    const both = await render(
      <>
        <Toggle source="public.test:8443" />
        <Toggle source="local.test" />
      </>,
    );
    await fireEvent(screen.getByLabelText("public.test:8443"), "valueChange", true);
    await waitFor(() => expect(secureStore.setItemAsync).toHaveBeenCalledWith("cadenza.sync.new-copies.public.test_8443", "1"));
    expect(screen.getByLabelText("public.test:8443").props.value).toBe(true);
    expect(screen.getByLabelText("local.test").props.value).toBe(false);
    // Opening the other source's settings afresh still shows it off.
    await both.rerender(<Toggle key="fresh" source="local.test" />);
    await waitFor(() => expect(secureStore.getItemAsync).toHaveBeenLastCalledWith("cadenza.sync.new-copies.local.test"));
    expect(screen.getByLabelText("local.test").props.value).toBe(false);
  });

  it("reads a source's saved choice back", async () => {
    await secureStore.setItemAsync(syncNewCopiesKey("again.test"), "1");
    await render(<Toggle source="again.test" />);
    await waitFor(() => expect(screen.getByLabelText("again.test").props.value).toBe(true));
  });
});
