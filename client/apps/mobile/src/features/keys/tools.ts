/** What every screen about keys checks, seals and remembers with, on this phone. */
import { keyPins, type KeyTools } from "@cadenza/key-card";
import { keyCrypto } from "@cadenza/key-card/seal";
import { phonePins } from "./pinStore";

export const tools: KeyTools = { crypto: keyCrypto, pins: keyPins, store: phonePins };
