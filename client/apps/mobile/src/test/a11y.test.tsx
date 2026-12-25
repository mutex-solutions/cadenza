import { describe, expect, it } from "@jest/globals";
import { render } from "@testing-library/react-native";
import { Pressable, Text, View } from "react-native";
import { screenReaderProblems } from "./a11y";

describe("screenReaderProblems", () => {
  it("flags a pressable with neither a label nor text, and one with no role", async () => {
    await render(
      <View>
        <Pressable testID="icon" accessibilityRole="button" onPress={() => undefined}>
          <View />
        </Pressable>
        <Pressable testID="bare" onPress={() => undefined}>
          <Text>Open</Text>
        </Pressable>
      </View>,
    );
    expect(screenReaderProblems()).toEqual(["button#icon", "pressable#bare has no role"]);
  });
  it("flags a button inside a pressable row unless the row offers it as an action", async () => {
    await render(
      <View>
        <Pressable testID="row" accessibilityRole="button" accessibilityLabel="home" onPress={() => undefined}>
          <Pressable testID="in" accessibilityRole="button" onPress={() => undefined}>
            <Text>Sign in</Text>
          </Pressable>
        </Pressable>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="work"
          accessibilityActions={[{ name: "Sign in" }]}
          onPress={() => undefined}
        >
          <Pressable accessibilityRole="button" onPress={() => undefined}>
            <Text>Sign in</Text>
          </Pressable>
        </Pressable>
      </View>,
    );
    expect(screenReaderProblems()).toEqual(["button#in inside button#row"]);
  });
  it("flags a button inside something read as one, which no swipe reaches", async () => {
    await render(
      <View accessible accessibilityRole="header" accessibilityLabel="Work, signed out">
        <Pressable accessibilityRole="button" onPress={() => undefined}>
          <Text>Sign in</Text>
        </Pressable>
      </View>,
    );
    expect(screenReaderProblems()).toEqual(["button inside header"]);
  });
  it("accepts a label or text inside, and skips hidden parts", async () => {
    await render(
      <View>
        <Pressable accessibilityRole="button" accessibilityLabel="Close" onPress={() => undefined} />
        <Pressable accessibilityRole="button" onPress={() => undefined}>
          <Text>Save</Text>
        </Pressable>
        <View accessibilityElementsHidden>
          <Pressable onPress={() => undefined} />
        </View>
      </View>,
    );
    expect(screenReaderProblems()).toEqual([]);
  });
});
