import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { NameField } from "./NameField";

const LONG = "nguyen.thi.minh.chau.nguyen";

async function show(typed: string) {
  const did = { type: jest.fn(), submit: jest.fn(), pick: jest.fn() };
  await render(
    <NameField
      label="@name"
      typed={typed}
      refusal={{ error: "", offer: "Free:", names: [] }}
      onType={did.type}
      onSubmit={did.submit}
      onPick={did.pick}
    />,
  );
  return { ...did, field: screen.getByTestId("name-field") };
}

describe("NameField", () => {
  it("wraps a long name instead of scrolling it, so no part of it is out of sight behind the @", async () => {
    const { field } = await show(LONG);
    expect(field).toHaveProp("multiline", true);
    expect(field).toHaveProp("scrollEnabled", false);
    // The @ stands before the name's first line, not in the middle of two.
    expect(field.parent).toHaveStyle({ alignItems: "flex-start" });
  });

  it("is still one line to type: Return saves, and a pasted line break is no part of the name", async () => {
    const { field, type, submit } = await show("mai");
    expect(field).toHaveProp("submitBehavior", "blurAndSubmit");
    await fireEvent(field, "submitEditing");
    expect(submit).toHaveBeenCalledTimes(1);
    await fireEvent.changeText(field, " @mai\n.tran\r\n");
    expect(type).toHaveBeenLastCalledWith("mai.tran");
  });
});
