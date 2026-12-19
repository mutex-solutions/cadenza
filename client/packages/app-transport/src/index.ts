/**
 * @packageDocumentation
 * How the apps talk to a Cadenza server: the typed client over the endpoint
 * table generated from the spec, file uploads, and the sync engine that
 * follows the server's change log and keeps an offline copy. The generated
 * types and endpoint table themselves are the `@cadenza/app-transport/api` entry.
 */
export { ApiError, createClient, csrfFromCookies, errorFromResponse } from "./client.ts";
export type { Client, Input, Output } from "./client.ts";
export { errorLine, errorParts } from "./errorText.ts";
export { uploadFiles } from "./upload.ts";
export type { UploadItem } from "./upload.ts";
export { indexedDBStorage, memoryStorage } from "./storage.ts";
export type { KV } from "./storage.ts";
export { SyncEngine } from "./sync/SyncEngine.ts";
export type { SyncState } from "./sync/types.ts";
