// A picture that could not be drawn is tried again when a reload brings its new link, not up to a minute later.
import { expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { LibraryScreen } from "./LibraryScreen";

const link = (sig: number) => `https://s.example/files/${"a".repeat(64)}?sig=${sig}`;
const libs = (sig: number) => [
  sourceLib("home", [libItem("a1", { thumb_url: link(sig), files: { count: 1, ext: "png", type: "image/png", size: 9 } })]),
];
const image = () => screen.queryByTestId("row-thumb-image", { includeHiddenElements: true });

it("shows a picture again with the first reload after its link failed", async () => {
  const library = fakeLibrary({ libs: libs(1) });
  const { Wrapper } = shellWith(library);
  const menu = { copyLink: jest.fn(), access: jest.fn() } as never;
  await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
  await fireEvent(screen.getByTestId("row-thumb-image", { includeHiddenElements: true }), "error");
  expect(image()).toBeNull();
  await act(async () => library.emit({ libs: libs(2) }));
  expect(image()?.props.source).toEqual({ uri: link(2) });
});
