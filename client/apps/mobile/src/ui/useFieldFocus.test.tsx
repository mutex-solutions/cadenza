import { expect, it, jest } from "@jest/globals";
import { AppState } from "react-native";
import { act, render } from "@testing-library/react-native";
import { screenReaderOn } from "../test/reader";
import { Field } from "./Field";

// Android says when a sheet covers the app's window ("blur").
const covers: (() => void)[] = [];
jest.spyOn(AppState, "addEventListener").mockImplementation(((type: string, run: () => void) => {
  if (type === "blur") covers.push(run);
  return { remove: () => undefined };
}) as never);
const { useFieldFocus } = jest.requireActual<typeof import("./useFieldFocus")>("./useFieldFocus");

function Form(props: { opened: boolean }) {
  const ref = useFieldFocus(props.opened);
  return props.opened ? <Field ref={ref} label="What should change?" /> : null;
}

it("goes to the field once it opens, at once also inside a sheet, where the button was too", async () => {
  const reader = screenReaderOn();
  await act(async () => covers.forEach((run) => run()));
  const view = await render(<Form opened={false} />);
  expect(await reader.focused()).toEqual([]);
  await view.rerender(<Form opened />);
  expect(await reader.focused()).toEqual(["What should change?"]);
  reader.off();
});
