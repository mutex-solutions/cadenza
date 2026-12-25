// The whole app around its screens: the library is a stand-in, the screen under test is the real one.
import { expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { StyleSheet, type ViewStyle } from "react-native";
import App from "../../App";
import { fakeClient, fakeSync } from "../test/artifact";
import type { Shell } from "./shell";

const mockShell: { nav?: Shell["nav"] } = {};
const mockSources = {
  list: [{ id: "home", name: "Home", url: "https://home.test", addedAt: 0 }],
  conns: {
    home: {
      source: { id: "home", name: "Home", url: "https://home.test" },
      signedIn: true,
      client: fakeClient({ access: () => ({ level: 2, new_readers: 0 }) }),
      sync: fakeSync(),
    },
  },
  modes: {},
  library: { subscribe: () => () => undefined, getState: () => ({ libs: [], allLibs: [] }) },
};
jest.mock(
  "react-native-safe-area-context",
  () => jest.requireActual<{ default: object }>("react-native-safe-area-context/jest/mock").default,
);
jest.mock("../native/secureStore", () => ({
  secureStore: { getItemAsync: async () => null, setItemAsync: async () => undefined, deleteItemAsync: async () => undefined },
}));
jest.mock("../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../native/photos", () => ({ pickPhotos: jest.fn(), pickMedia: jest.fn() }));
jest.mock("../features/settings/SettingsScreen", () => ({ SettingsScreen: () => null }));
jest.mock("../features/settings/SourceSettingsScreen", () => ({ SourceSettingsScreen: () => null }));
jest.mock("../features/shared/SharedCopyScreen", () => ({ SharedCopyScreen: () => null }));
jest.mock("../features/sources/SignInScreen", () => ({ SignInScreen: () => null }));
jest.mock("../native/disk", () => ({ sourceDisk: () => undefined }));
jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../features/note/notes", () => jest.requireActual<typeof import("../test/noteMocks")>("../test/noteMocks").notesModule);
jest.mock("../native/editorPage", () => ({ editorPage: async () => "" }));
jest.mock("../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("./useSources", () => ({ useSources: () => mockSources }));
jest.mock("./useInstallCheck", () => ({ useInstallCheck: () => true }));
jest.mock("./useIncoming", () => ({ useIncoming: () => undefined }));
jest.mock("./useSettingsSync", () => ({ useSettingsSync: () => undefined }));
jest.mock("./useForgetPeople", () => ({ useForgetPeople: () => undefined }));
jest.mock("./useWelcomeChoice", () => ({ useWelcomeChoice: () => [false, () => undefined] }));
jest.mock("./useLinkOpener", () => ({ useLinkOpener: () => ({ open: () => undefined }) }));
jest.mock("./Home", () => ({
  Home: () => {
    mockShell.nav = jest.requireActual<typeof import("./shell")>("./shell").useShell().nav;
    return null;
  },
}));

type Shown = ReturnType<typeof screen.getByRole>;

/** What is drawn after a button, over the screen it is in, and could take its taps. */
function over(button: Shown): unknown[] {
  const found: unknown[] = [];
  for (let at: Shown = button; at.parent; at = at.parent) {
    const beside = at.parent.children;
    for (const next of beside.slice(beside.indexOf(at) + 1)) {
      if (typeof next === "string" || next.props.pointerEvents === "none") continue;
      if (StyleSheet.flatten(next.props.style as ViewStyle)?.position === "absolute") found.push(next.props.style);
    }
  }
  return found;
}

it("has nothing lying over the canvas's Heading button, and can be swiped back", async () => {
  await render(<App />);
  await act(async () => mockShell.nav?.({ type: "push", screen: { name: "canvas", source: "home" } }));
  expect(over(screen.getByRole("button", { name: "Heading" }))).toEqual([]);
  expect(screen.getByTestId("swipe-back").props.onMoveShouldSetResponderCapture).toBeInstanceOf(Function);
});
