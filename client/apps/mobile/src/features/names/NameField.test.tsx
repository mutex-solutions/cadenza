import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { NameField } from "./NameField";
import { textAt } from "../../test/textSize";

const LONG = "nguyen.thi.minh.chau.nguyen";

async function show(typed: string) {
  const did = { type: jest.fn(), submit: jest.fn(), pick: jest.fn() };
  await render(
    <NameField
      label="@name"
      typed={typed}
      refusal={{ error: "", offer: "Available:", names: [] }}
      onType={did.type}
      onSubmit={did.submit}
      onPick={did.pick}
    />,
  );
  return { ...did, field: screen.getByTestId("name-field") };
}

describe("NameField", () => {
  it("has the free names in a block of their own, so the second row doesn't start under the words before them", async () => {
    textAt(1);
    const refusal = { error: "@mai isn't available.", offer: "Available:", names: ["tran.thi.mai.47", "tran.thi.mai.82"] } as const;
    await render(<NameField label="@name" typed="mai" refusal={refusal} onType={jest.fn()} onPick={jest.fn()} />);
    const names = screen.getByTestId("name-free-tran.thi.mai.47").parent;
    expect(screen.getByTestId("name-free-tran.thi.mai.82").parent).toBe(names);
    expect(names).toHaveStyle({ flexWrap: "wrap", flex: 1 });
    expect(screen.getByText("Available:").parent).not.toBe(names);
  });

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
