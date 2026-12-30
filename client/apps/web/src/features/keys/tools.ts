/** What the screens about keys work with in a browser: the real checks and sealing, and the pins it keeps. */
import type { KeyParts } from "@cadenza/app-state/keys/parts";
import { keyPins } from "@cadenza/key-card";
import { keyCrypto } from "@cadenza/key-card/seal";
import { browserPins } from "./pinStore.ts";

export const webKeys: KeyParts = { crypto: keyCrypto, pins: keyPins, store: browserPins };
