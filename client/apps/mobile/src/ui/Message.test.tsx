import { describe, expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { Message } from "./Message";
import { screenReaderProblems } from "../test/a11y";

describe("Message", () => {
  it("is announced politely", async () => {
    await render(<Message kind="error">Wrong code</Message>);
    expect(screen.getByText("Wrong code").props.accessibilityLiveRegion).toBe("polite");
    expect(screenReaderProblems()).toEqual([]);
  });
});
