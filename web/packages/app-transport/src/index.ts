/**
 * @packageDocumentation
 * How the apps talk to a Cadenza server: the typed client over the endpoint
 * table generated from the spec, file uploads, and the sync engine that
 * follows the server's change log and keeps an offline copy. The generated
 * types and endpoint table themselves are the `@cadenza/app-transport/api` entry.
 */
export { ApiError, CSRF_HEADER, createClient, csrfFromCookies, errorFromResponse, fillPath } from "./client.ts";
export type { CallOptions, Client, ClientOptions, Input, Output } from "./client.ts";
export { fileRef, sha256Hex, uploadFiles } from "./upload.ts";
export type { UploadItem, UploadOptions } from "./upload.ts";
export { indexedDBStorage, memoryStorage } from "./storage.ts";
export type { KV } from "./storage.ts";
export { SyncEngine, isUnread } from "./sync.ts";
export type { Connection, EventSourceFactory, EventSourceLike, SyncOptions, SyncState } from "./sync.ts";
