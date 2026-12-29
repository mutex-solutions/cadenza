import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Platform, StyleSheet } from "react-native";
import { ArtifactHead } from "../features/artifact/ArtifactHead";
import { ItemRow } from "../features/library/ItemRow";
import { screenReaderProblems } from "../test/a11y";
import { fakeLibrary, libItem, shellWith } from "../test/library";
import { SafeArea } from "../test/safeArea";
import { fakeClient, InSource } from "../test/source";
import { textAt } from "../test/textSize";
import { Cell } from "./Cell";
import { OptionCard } from "./OptionCard";
import { SettingRow } from "./SettingRow";
import { SettingLabel } from "./SettingPage";
import { Sheet } from "./Sheet";
import { Title } from "./Title";
import { Text, TypeContext } from "./Text";

/** An iPhone's largest text. */
const LARGEST = 3.12;
/** The width of a letter of the app's font beside its height. */
const LETTER = 0.6;

/** How wide a word of the text is drawn, once its place, or `box`, was measured. */
async function wide(word: string, text: string | RegExp, width: number, box?: string) {
  const layout = { nativeEvent: { layout: { x: 0, y: 0, width, height: 40 } } };
  const at = box ? screen.getByTestId(box) : screen.getByText(text);
  // A card measures the line its title stands in.
  await fireEvent(at.props.onLayout ? at : at.parent!, "layout", layout);
  const { style, maxFontSizeMultiplier: most } = screen.getByText(text).props as { style: object; maxFontSizeMultiplier?: number };
  const { fontSize = 0 } = StyleSheet.flatten(style) as { fontSize?: number };
  return word.length * fontSize * LETTER * Math.min(LARGEST, most ?? LARGEST);
}

beforeEach(() => textAt(LARGEST));

describe("a title with the largest text", () => {
  const noop = () => undefined;
  it("in a library row has room for its longest word, and the time goes below it", async () => {
    const item = libItem("a1", { title: "Authentication for the team" });
    await render(<ItemRow item={item} place={{ first: true, last: true }} now={Date.now()} onOpen={noop} onMenu={noop} />);
    expect(await wide("Authentication", item.title!, 258)).toBeLessThanOrEqual(258);
    expect(StyleSheet.flatten(screen.getByText(item.title!).props.style)).toMatchObject({ flexBasis: "100%" });
    expect(StyleSheet.flatten(screen.getByText(item.title!).parent?.props.style)).toMatchObject({ flexWrap: "wrap" });
  });
  it("in an artifact", async () => {
    const { Wrapper } = shellWith(fakeLibrary());
    const view = { thread: { id: "t1", title: "Infrastructure review", updated_at: 1 }, posts: [] } as unknown as Parameters<
      typeof ArtifactHead
    >[0]["view"];
    await render(
      <Wrapper>
        <InSource client={fakeClient({}).client}>
          <ArtifactHead view={view} tabs={[]} onVersion={noop} onNewer={noop} onRestore={noop} onPeople={noop} onChanged={noop} pending />
        </InSource>
      </Wrapper>,
    );
    expect(await wide("Infrastructure", "Infrastructure review", 358)).toBeLessThanOrEqual(358);
  });
  it("in a sheet", async () => {
    await render(
      <SafeArea>
        <Sheet visible title="Notifications" onClose={noop}>
          {null}
        </Sheet>
      </SafeArea>,
    );
    expect(await wide("Notifications", "Notifications", 302)).toBeLessThanOrEqual(302);
  });
  it("in the settings: a row, a group's name, a cell and a card", async () => {
    await render(
      <>
        <SettingRow title="Notifications" value="On" testID="row" />
        <SettingRow title="Accessibility" chevron onPress={noop} testID="arrow" />
        <SettingLabel>Administration</SettingLabel>
        <Cell title="Synchronization" />
        <OptionCard title="Authentication" onPress={noop} />
      </>,
    );
    expect(await wide("Notifications", "Notifications", 356, "row")).toBeLessThanOrEqual(356 - 32);
    // The arrow grows with the text.
    expect(await wide("Accessibility", "Accessibility", 356, "arrow")).toBeLessThanOrEqual(356 - 32 - 10 - 18 * LARGEST);
    expect(await wide("Administration", "Administration", 350)).toBeLessThanOrEqual(350);
    expect(await wide("Synchronization", "Synchronization", 324)).toBeLessThanOrEqual(324);
    expect(await wide("Authentication", "Authentication", 280)).toBeLessThanOrEqual(280);
    expect(screenReaderProblems()).toEqual([]);
  });
});

describe("Title", () => {
  const most = () => screen.getByText(/./).props.maxFontSizeMultiplier as number | undefined;
  const place = (width: number) =>
    fireEvent(screen.getByText(/./), "layout", { nativeEvent: { layout: { x: 0, y: 0, width, height: 40 } } });

  it("stays as large as the reader set it while its words have room", async () => {
    await render(<Title style={{ fontSize: 14 }}>Plan for May</Title>);
    await place(358);
    expect(most()).toBeGreaterThanOrEqual(LARGEST);
  });
  it("breaks a word longer than the line, and doesn't get smaller than 155 % for it", async () => {
    await render(<Title style={{ fontSize: 24 }}>cadenza-server_configuration_reference.production.yaml</Title>);
    await place(358);
    expect(most()).toBe(1.55);
    expect(screen.getByText(/./).props.numberOfLines).toBeUndefined();
  });
  it.each([1, 1.3, 1.55])("leaves text at %s as it is", async (scale) => {
    textAt(scale);
    await render(<Title style={{ fontSize: 24 }}>Infrastructure</Title>);
    expect(most()).toBeUndefined();
  });
  it("counts the app's own Text size", async () => {
    await render(
      <TypeContext.Provider value={{ scale: 1.25, mono: "Geist Mono", sans: "Geist" }}>
        <Title style={{ fontSize: 24 }}>Infrastructure</Title>
      </TypeContext.Provider>,
    );
    await place(358);
    // The size it is drawn with has the 1.25 in it already.
    expect("Infrastructure".length * 24 * 1.25 * LETTER * most()!).toBeLessThanOrEqual(358);
  });
  it("leaves out the room at its own sides", async () => {
    await render(<Title style={{ fontSize: 24, paddingHorizontal: 20 }}>Infrastructure</Title>);
    await place(400);
    expect("Infrastructure".length * 24 * LETTER * most()!).toBeLessThanOrEqual(400 - 40);
  });
  it("goes by the words it is told when more than the title is drawn in it", async () => {
    await render(
      <Title testID="heading" words="Infrastructure" style={{ fontSize: 24 }}>
        Infrastructure <Text>3 sessions</Text>
      </Title>,
    );
    await fireEvent(screen.getByTestId("heading"), "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 358, height: 40 } } });
    const { maxFontSizeMultiplier } = screen.getByTestId("heading").props as { maxFontSizeMultiplier: number };
    expect("Infrastructure".length * 24 * LETTER * maxFontSizeMultiplier).toBeLessThanOrEqual(358);
  });
  describe("the height of its lines", () => {
    afterEach(() => {
      jest.restoreAllMocks();
    });
    const lines = () => StyleSheet.flatten(screen.getByText(/./).props.style).lineHeight;
    const title = (text: string) => render(<Title style={{ fontSize: 24, lineHeight: 30 }}>{text}</Title>);
    it("is the font's own on Android once the letters stop growing", async () => {
      jest.replaceProperty(Platform, "OS", "android");
      await title("Infrastructure");
      await place(358);
      expect(lines()).toBeUndefined();
    });
    it("stays on Android while they still grow", async () => {
      jest.replaceProperty(Platform, "OS", "android");
      await title("May");
      await place(358);
      expect(lines()).toBe(30);
    });
    it("stays on an iPhone, which makes it smaller with the letters", async () => {
      await title("Infrastructure");
      await place(358);
      expect(lines()).toBe(30);
    });
    it("is the font's own on Android in a settings row too", async () => {
      jest.replaceProperty(Platform, "OS", "android");
      await render(<SettingRow title="Synchronization of everything" chevron onPress={() => undefined} testID="row" />);
      await fireEvent(screen.getByTestId("row"), "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 300, height: 40 } } });
      expect(lines()).toBeUndefined();
    });
  });
  it("draws the next title in a place of the same size right at once", async () => {
    const first = await render(<Title style={{ fontSize: 24 }}>Infrastructure</Title>);
    await place(300);
    const was = most();
    await first.unmount();
    await render(<Title style={{ fontSize: 24 }}>Infrastructure</Title>);
    expect(most()).toBe(was);
  });
  // One wide in the styles; a phone rounds it up to whole pixels.
  it.each([1, 3 / 2.625, 2])("takes nothing from a heading only a screen reader meets, drawn %s wide", async (width) => {
    const title = (style: object) => <Title style={style}>Infrastructure</Title>;
    const plain = { fontSize: 15 };
    const first = await render(title(plain));
    const was = most();
    expect(was).toBeGreaterThan(1.55);
    await first.rerender(title({ ...plain, position: "absolute", width: 1 }));
    await place(width);
    // The same heading, seen again, and the next one of its size.
    await first.rerender(title(plain));
    expect(most()).toBe(was);
    await first.unmount();
    await render(title(plain));
    expect(most()).toBe(was);
  });
});
