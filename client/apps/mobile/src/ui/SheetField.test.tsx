import { expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SheetField } from "./SheetField";
import { SheetScroll } from "./sheetScroll";

it("asks the sheet to bring the field into sight when you start to write", async () => {
  const show = jest.fn();
  const onFocus = jest.fn();
  await render(
    <SheetScroll.Provider value={show}>
      <SheetField label="Your answer" testID="field" onFocus={onFocus} />
    </SheetScroll.Provider>,
  );
  expect(show).not.toHaveBeenCalled();
  await fireEvent(screen.getByTestId("field"), "focus");
  expect(show).toHaveBeenCalledTimes(1);
  expect(show).toHaveBeenCalledWith(expect.anything());
  expect(onFocus).toHaveBeenCalledTimes(1);
});
