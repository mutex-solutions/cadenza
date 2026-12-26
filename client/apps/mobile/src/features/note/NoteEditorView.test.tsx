import { describe, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import * as ReactNative from "react-native";
import type { Ref } from "react";
import { NoteEditorView } from "./NoteEditorView";

interface WebProps {
  ref?: Ref<unknown>;
  source?: { html?: string; baseUrl?: string };
  onMessage?: (e: { nativeEvent: { data: string } }) => void;
}
const mockPage: { give: (html: string) => void; props?: WebProps; scripts: string[]; focused: number } = {
  give: () => undefined,
  scripts: [],
  focused: 0,
};
jest.mock("../../native/editorPage", () => ({ editorPage: () => new Promise<string>((done) => (mockPage.give = done)) }));
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("react-native-webview", () => ({
  WebView(props: WebProps) {
    const { useImperativeHandle } = jest.requireActual<typeof import("react")>("react");
    useImperativeHandle(props.ref, () => ({
      injectJavaScript: (js: string) => mockPage.scripts.push(js),
      requestFocus: () => mockPage.focused++,
    }));
    mockPage.props = props;
    const { View } = jest.requireActual<typeof import("react-native")>("react-native");
    return <View testID="webview" />;
  },
}));

describe("the note editor's page", () => {
  it("is read from the app's files, and the editor opens when it is there", async () => {
    await render(<NoteEditorView text="# A" readOnly={false} vim={false} pictures={{}} />);
    expect(screen.queryByTestId("webview")).toBeNull();
    await act(async () => mockPage.give("<html>the page</html>"));
    expect(screen.getByTestId("webview")).toBeTruthy();
    expect(mockPage.props?.source).toEqual({ html: "<html>the page</html>", baseUrl: "about:blank" });
  });

  /** The page answers that it shows the text. */
  async function shows(text: string) {
    await act(async () => mockPage.give("<html></html>"));
    await act(async () => mockPage.props?.onMessage?.({ nativeEvent: { data: JSON.stringify({ type: "ready" }) } }));
    await act(async () => mockPage.props?.onMessage?.({ nativeEvent: { data: JSON.stringify({ type: "text", count: 0, text }) } }));
  }
  const asked = () => mockPage.scripts.filter((js) => js.includes('"action":"focus"')).length;

  it("is as large as the phone's text size asks, as every other screen", async () => {
    Object.assign(mockPage, { scripts: [], focused: 0 });
    const size = jest.spyOn(ReactNative, "useWindowDimensions").mockReturnValue({ width: 360, height: 800, scale: 3, fontScale: 2 });
    await render(<NoteEditorView text="# A" readOnly={false} vim={false} pictures={{}} />);
    await shows("# A");
    expect(mockPage.scripts.join("\n")).toMatch(/"scale":2\b/);
    size.mockRestore();
  });

  it("puts the caret into a new note, and leaves a written one alone", async () => {
    Object.assign(mockPage, { scripts: [], focused: 0 });
    const fresh = await render(<NoteEditorView text="" readOnly={false} vim={false} pictures={{}} />);
    await shows("");
    expect([mockPage.focused, asked()]).toEqual([1, 1]);
    await shows("");
    expect([mockPage.focused, asked()]).toEqual([1, 1]);
    await fresh.unmount();

    Object.assign(mockPage, { scripts: [], focused: 0 });
    await render(<NoteEditorView text="# Written" readOnly={false} vim={false} pictures={{}} />);
    await shows("# Written");
    expect([mockPage.focused, asked()]).toEqual([0, 0]);
  });
});
