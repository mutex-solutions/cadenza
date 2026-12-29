import { useRef, type ComponentProps, type ComponentRef } from "react";
import { View } from "react-native";
import { Field } from "./Field";
import { useSheetScroll } from "./sheetScroll";

/** A Field in a Sheet that comes into sight when you start to write: with large text what is above it fills the sheet. */
export function SheetField(props: ComponentProps<typeof Field>) {
  const show = useSheetScroll();
  const field = useRef<ComponentRef<typeof View>>(null);
  return (
    <View ref={field} collapsable={false}>
      <Field
        {...props}
        onFocus={(e) => {
          show(field.current);
          props.onFocus?.(e);
        }}
      />
    </View>
  );
}
