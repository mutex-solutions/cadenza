import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { AppBar } from "./AppBar";

describe("AppBar", () => {
  it("shows Cadenza and opens add and the library menu", async () => {
    const onAdd = jest.fn();
    const onMore = jest.fn();
    await render(<AppBar onAdd={onAdd} onMore={onMore} />);
    expect(screen.getByRole("header")).toHaveTextContent(/Cadenza/);
    await fireEvent.press(screen.getByRole("button", { name: "Add" }));
    expect(onAdd).toHaveBeenCalledTimes(1);
    expect(onMore).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "More" }));
    expect(onMore).toHaveBeenCalledTimes(1);
  });
});
