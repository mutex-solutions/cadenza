import { expect, it, jest } from "@jest/globals";
import { aThread, aView } from "../../test/artifact";
import { openArtifact, pageSays } from "../../test/openArtifact";

const mockInject = jest.fn((_: string) => undefined);
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  function WebView(props: { ref?: unknown }) {
    React.useImperativeHandle(props.ref as never, () => ({ injectJavaScript: mockInject }));
    return React.createElement(View, { ...props, ref: undefined, testID: "webview" });
  }
  return { WebView };
});

it("gives the page the picture of a drawing that only an earlier version has", async () => {
  const scene = { name: "map.excalidraw", sha256: "scene", size: 1, type: "application/octet-stream" };
  const picture = { name: "drawing-scene.webp", sha256: "its-picture", size: 1, type: "image/webp" };
  const post = (seq: number, files: (typeof scene)[]) => ({
    id: `p${seq}`,
    seq,
    title: "Trip",
    created_at: 1,
    summary_html: '<p><img src="cadenza-file:scene" alt="Map"></p>',
    attachments: files.map((file, index) => ({ index, file })),
  });
  await openArtifact(aView({ thread: aThread({ kind: "canvas" }), posts: [post(1, [scene, picture]), post(2, [scene])] }));
  await pageSays({ type: "ready" });
  const drawn = mockInject.mock.calls.map(([js]) => js).filter((js) => js.includes("__cz.render"));
  expect(drawn).toHaveLength(1);
  expect(drawn[0]).toContain('"id":"p2"');
  expect(drawn[0]).toContain("its-picture");
});
