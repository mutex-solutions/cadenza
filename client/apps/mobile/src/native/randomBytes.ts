// Random bytes from the system: React Native has no Web Crypto.
import * as Crypto from "expo-crypto";

export const randomBytes = (n: number): Uint8Array => Crypto.getRandomBytes(n);
