import { expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { useSavedPlace } from "./newPlace";
import { secureStore } from "./secureStore";

jest.mock("./secureStore", () => ({ secureStore: { getItemAsync: jest.fn(async () => "source:home") } }));

it("never gives the place read for something before, not even for one picture", async () => {
  const seen: [string, string | undefined][] = [];
  const view = await renderHook(
    ({ when }: { when: string }) => {
      const place = useSavedPlace(when);
      seen.push([when, place]);
      return place;
    },
    { initialProps: { when: "a" } },
  );
  await act(async () => undefined);
  expect(view.result.current).toBe("source:home");
  jest.mocked(secureStore.getItemAsync).mockResolvedValue("source:work");
  await view.rerender({ when: "b" });
  await act(async () => undefined);
  expect(view.result.current).toBe("source:work");
  expect(seen).not.toContainEqual(["b", "source:home"]);
});
