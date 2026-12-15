/**
 * @packageDocumentation
 * What the web and phone apps share beyond talking to the server: the stores
 * that hold cross-feature state (library, sources, settings) and the plain
 * rules both apps follow, such as filters, grouping, row wording, links,
 * sign-in and device approval. No DOM and no React.
 */
export { MAX_IMAGE_SIDE, PREVIEW_SIDE, WEBP_QUALITY, browserImageConverter, fitWithin, withExtension } from "./image.ts";
export type { BrowserImageDeps, ConvertedImage, ImageConverter } from "./image.ts";
export { NOT_A_LINK, linkOutcome, openInAppUrl, parseLink } from "./links/pastedLink.ts";
export type { LinkKind, LinkOutcome, ParsedLink } from "./links/pastedLink.ts";
export { agentLabel, clock, fileSize, postLabel, statusLabel, timeAgo } from "./format.ts";
export {
  LEVEL_NAMES,
  decisionMessage,
  expiresIn,
  grantLabel,
  machineName,
  openRequestsFor,
  ruleLabel,
  sessionName,
} from "./artifact/access.ts";
export type { Decision, Names, Rule } from "./artifact/access.ts";
export { answerSummary, artifactCards } from "./artifact/cards.ts";
export type { AnsweredCard, ArtifactCards } from "./artifact/cards.ts";
export { OWNER_KINDS, agoText, artifactCrumbs, artifactMeta, isOwnArtifact } from "./artifact/heading.ts";
export type { Crumb, Kinded } from "./artifact/heading.ts";
export { prefixLine, wrapSelection } from "./artifact/markdown-edit.ts";
export { inlineSpans, markdownBlocks } from "./artifact/markdown-preview.ts";
export type { MdBlock, Span } from "./artifact/markdown-preview.ts";
export type { Edit } from "./artifact/markdown-edit.ts";
export { looksSecret, maxUploadBytes, uploadProblem, uploadTitle } from "./artifact/uploads.ts";
export { ACCESS_LEVELS, DEFAULT_LEVEL, levelChangedMessage, levelTitle, narrowingNote } from "./settings/levels.ts";
export type { AccessLevel } from "./settings/levels.ts";
export {
  codeComplete,
  machineLine,
  muteFor,
  muteLine,
  normalizeCode,
  pairFromLink,
  sessionLine,
  sessionLabel,
  sessionsOn,
  shortPath,
} from "./settings/machines.ts";
export { grantRemovedMessage, grantedArtifacts, groupGrants, muteName, requestLine, subjectName, titleOf } from "./settings/permissions.ts";
export type { PermissionGroup, PermissionNames, PermissionRow } from "./settings/permissions.ts";
export { SettingsStore, settingsEvent } from "./settings/store.ts";
export type { SettingsState } from "./settings/store.ts";
export {
  ALSO_OPTIONS,
  GROUP_OPTIONS,
  NO_FILTERS,
  WHO_OPTIONS,
  isFiltered,
  menuFilterCount,
  toQuery,
  toggleAlso,
} from "./library/filters.ts";
export type { Also, GroupBy, LibraryFilters, Who } from "./library/filters.ts";
export { buildSections, rowOrder } from "./library/sections.ts";
export type { Section, SessionBlock } from "./library/sections.ts";
export {
  agentInitials,
  emptyText,
  filterTags,
  removeTag,
  resultCount,
  rowFlag,
  rowLabel,
  rowWhat,
  shortAgo,
  shortSession,
  spokenAgo,
  tabTitle,
} from "./library/wording.ts";
export type { FilterTag } from "./library/wording.ts";
export { LibraryStore } from "./library/store.ts";
export type { LibraryState, LibraryStoreOptions } from "./library/store.ts";
export {
  EMPTY_FILTER,
  filterCount,
  isFiltering,
  pick,
  removeSourceTag,
  resultLine,
  sourceEmptyText,
  sourceFilterTags,
  toLibraryQuery,
} from "./library/sourceFilter.ts";
export type { FilterNames, LibraryFilter, SourceFilterTag, Where } from "./library/sourceFilter.ts";
export { bandDetail, libraryRows } from "./library/rows.ts";
export type { LibraryMachine, LibraryRow, LibraryRowOptions, SourceLibrary } from "./library/rows.ts";
export { kindText, rowAccessibleLabel, rowStatus } from "./library/status.ts";
export type { RowStatus, RowStatusOptions } from "./library/status.ts";
export { ONLINE_WITHIN_MS, SourcesLibraryStore } from "./library/sourcesStore.ts";
export type { SourceConnection, SourcesLibraryState, SourcesLibraryStoreOptions } from "./library/sourcesStore.ts";
export {
  HOSTED_URL,
  addSource,
  defaultName,
  orderSources,
  parseSources,
  removeSource,
  renameSource,
  serializeSources,
  sourceForUrl,
  sourceId,
} from "./sources/sources.ts";
export type { AddSourceResult, Source } from "./sources/sources.ts";
export { checkServerUrl, isPrivateHost } from "./sources/url.ts";
export type { ServerUrlCheck } from "./sources/url.ts";
export { looksLikeLink, openInCadenzaUrl, parseAppLink, webUrl } from "./links/appLink.ts";
export type { LinkTarget, WebTarget } from "./links/appLink.ts";
export {
  APP_REDIRECT,
  SIGNIN_PATH,
  TOKEN_PATH,
  base64url,
  createPkce,
  exchangeCode,
  needsRefresh,
  readSignInReturn,
  refreshTokens,
  signInUrl,
} from "./signin/appSignIn.ts";
export type { CryptoDeps, Pkce, SignInReturn, Tokens } from "./signin/appSignIn.ts";
export {
  DEVICE_POLL_MS,
  DeviceRefusedError,
  pendingLine,
  refusalText,
  requestApproval,
  trustedLine,
  waitForApproval,
} from "./devices/approval.ts";
export type { DeviceRefusal, DeviceSignIn, WaitOptions } from "./devices/approval.ts";
export { accountActions, accountName, firstName, importExport, importSummary, isAdmin, megabytes, roleLabel } from "./accounts/accounts.ts";
export type { AccountActions } from "./accounts/accounts.ts";
export {
  appRequest,
  deviceSubtitle,
  emailLinkSent,
  issuerProblem,
  linkToken,
  looksLikeEmail,
  methodPhrase,
  parseDomains,
  securityEntryDetail,
  securityEntryText,
  signinButtons,
} from "./signin/wording.ts";
