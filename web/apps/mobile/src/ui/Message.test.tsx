import { describe, expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { Message } from "./Message";

describe("Message", () => {
  it("is announced politely", async () => {
    await render(<Message kind="error">Wrong code</Message>);
    expect(screen.getByText("Wrong code").props.accessibilityLiveRegion).toBe("polite");
  });
});
