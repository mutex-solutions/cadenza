/** The part of expo-secure-store the app uses; injectable for tests. */
export interface SecureStoreLike {
  getItemAsync(key: string): Promise<string | null>;
  setItemAsync(key: string, value: string): Promise<void>;
  deleteItemAsync(key: string): Promise<void>;
}

/** Where a v0.1 phone kept its one server, token and push device; read once to move them into the sources (sourceStore.ts). */
export const TOKEN_KEY = "cadenza.token";
export const SERVER_KEY = "cadenza.server";
export const DEVICE_KEY = "cadenza.device";
