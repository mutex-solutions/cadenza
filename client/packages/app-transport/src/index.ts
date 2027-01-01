/**
 * @packageDocumentation
 * How the apps talk to a Cadenza server: the typed client, file uploads and the sync engine.
 */
export { PlainError } from "./apiError.ts";
export { heldBack, orSay } from "./sayWhy.ts";
export { addEndpoints, ApiError, csrfFromCookies, endpointOf, neverLeft } from "./client.ts";
export type { Client, Input, Output, ParamNames, RequestSession } from "./client.ts";
export { createClient } from "./everyCall.ts";
export { clockError, hearServer, leftOf, serverNow, steadyNow } from "./serverClock.ts";
export { errorFromResponse } from "./errorResponse.ts";
export { exactJson, exactNumber, isExact, readJson, writeJson, written } from "./exactNumbers.ts";
export { goneIsDone } from "./gone.ts";
export { errorLine, errorParts } from "./errorText.ts";
export { clipFileName, clipNameTitle } from "./fileNames.ts";
export { clipChars, clipTitle, seenLetters } from "./letters.ts";
export { shortened, titleFits } from "./titleWords.ts";
export { FILE_LIMIT_MS, withTimeLimit } from "./timeLimit.ts";
export { downloadCopy, elsewhere, fetchFile, fileAddress, fileLinkOk } from "./download.ts";
export type { FileAt } from "./download.ts";
export { withStored } from "./storedFiles.ts";
export { base64Bytes, sha256Hex, uploadFiles } from "./upload.ts";
export type { UploadItem, UploadOptions } from "./upload.ts";
export { indexedDBStorage, memoryStorage } from "./storage.ts";
export type { KV } from "./storage.ts";
export { deviceChange, readArtifact } from "./sync/deviceChange.ts";
export { EMPTY as emptySyncState } from "./sync/emptyState.ts";
export { deleteSavedCopy } from "./sync/copyKey.ts";
export { SyncEngine } from "./sync/SyncEngine.ts";
export type { SyncState } from "./sync/types.ts";
export { noting, type AskedReads } from "./sync/noting.ts";
