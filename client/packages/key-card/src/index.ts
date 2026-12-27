export { fakeKeyTools } from "./fake.ts";
export {
  buttonWord,
  callsOf,
  computerButtons,
  computerName,
  Computers,
  NAME_LETTERS,
  pairingWords,
  readComputer,
  samePin,
  type Computer,
  type ComputerButton,
  type ComputerCalls,
  type ComputersState,
} from "./computers.ts";
// Empty until the rules both apps share are written.
export {} from "./state.ts";
export type { ComputerSlot, HistorySlot, KeyPlace, RequestSlot } from "./slots.ts";
export { strongest } from "./strongest.ts";
export type { Admin } from "@cadenza/app-transport/keysApi";
export type {
  Checked,
  CheckedPair,
  Context,
  Expected,
  KeyCrypto,
  KeyPair,
  KeyPins,
  KeyRequest,
  KeyTools,
  Pin,
  PinIntent,
  PinStore,
  Row,
  Why,
} from "./types.ts";
