/**
 * @packageDocumentation
 * Web building blocks the web app composes: buttons, fields, selects,
 * segmented controls, switches, menus, dialogs (sheets on a phone), toasts,
 * icons, error text, and the useAction hook. React, no app logic.
 */
export { AuthPage } from "./AuthPage.tsx";
export { Button } from "./Button.tsx";
export { Confirm } from "./Confirm.tsx";
export { Dialog } from "./Dialog.tsx";
export { ErrorText } from "./ErrorText.tsx";
export { Icon, Logo } from "./Icon.tsx";
export type { IconName } from "./Icon.tsx";
export { Menu, MenuItem, MenuPopup } from "./Menu.tsx";
export { MenuButton } from "./MenuButton.tsx";
export type { MenuParts } from "./MenuButton.tsx";
export { Segmented } from "./Segmented.tsx";
export { Select } from "./Select.tsx";
export { Switch } from "./Switch.tsx";
export { SwitchRow } from "./SwitchRow.tsx";
export { TextField } from "./TextField.tsx";
export { Toaster } from "./toaster.ts";
export { ToastView } from "./ToastView.tsx";
export { composing, focusables, trapTab } from "./focus.ts";
export { useAction } from "./useAction.ts";
export { useOpeningClick } from "./useOpeningClick.ts";
