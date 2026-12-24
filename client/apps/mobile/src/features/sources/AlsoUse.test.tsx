import { describe, expect, it, jest } from "@jest/globals";
import { S } from "@cadenza/strings";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { screenReaderProblems } from "../../test/a11y";
import { SafeArea } from "../../test/safeArea";
import { AlsoUse } from "./AlsoUse";

describe("AlsoUse", () => {
  it("names every source that would publish, and changes one choice at a time", async () => {
    const onChange = jest.fn();
    await render(
      <SafeArea>
        <AlsoUse host="acme.example" value={{ sync: true, publish: false }} onChange={onChange} publishers={["Home", "Studio", "Lab"]} />
      </SafeArea>,
    );
    expect(screen.getByText(`Connect Home, Studio and Lab to acme.example. ${S.sharing.connectionActions}`)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("also-publish"));
    expect(onChange).toHaveBeenLastCalledWith({ sync: true, publish: true });
    await fireEvent.press(screen.getByTestId("also-sync"));
    expect(onChange).toHaveBeenLastCalledWith({ sync: false, publish: false });
    expect(screenReaderProblems()).toEqual([]);
  });

  it("offers settings sync alone when nothing here can publish", async () => {
    await render(
      <SafeArea>
        <AlsoUse host="acme.example" value={{ sync: false, publish: false }} onChange={() => undefined} publishers={[]} />
      </SafeArea>,
    );
    expect(screen.getByRole("switch", { name: "Settings sync" })).toBeTruthy();
    expect(screen.queryByText("Public links")).toBeNull();
  });
});
