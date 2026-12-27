/** @packageDocumentation Stores and rules shared by the web and phone apps. */
export {
  MAX_IMAGE_SIDE,
  PREVIEW_SIDE,
  WEBP_QUALITY,
  browserImageConverter,
  dropPictureSpace,
  keepPictureSpace,
  fitWithin,
  pictureSpace,
  withExtension,
} from "./image.ts";
export type { ImageConverter } from "./image.ts";
export { licenceParts } from "./licenceParts.ts";
export { agentLabel, agoText, clock, dayText, fileSize, momentText, repoName, spellCode, statusLabel, timeAgo } from "./format.ts";
export {
  LEVEL_NAMES,
  decisionMessage,
  expiresIn,
  grantAgain,
  grantLabel,
  machineName,
  openRequestsFor,
  ruleLabel,
  sessionName,
} from "./artifact/access.ts";
export type { Decision, Names, Rule } from "./artifact/access.ts";
export {
  canSwitchEditing,
  editWords,
  grantRole,
  makerRow,
  commentRecipient,
  correctionRecipient,
  goesWith,
  recipient,
  settingEditors,
  stillEditsLine,
  stillReadsLine,
  surelyOut,
  versionBy,
  wantsEdit,
} from "./artifact/editing.ts";
export type { AgentRef, Goes, Recipient } from "./artifact/editing.ts";
export { loadFollowing } from "./sharing/following.ts";
export { cadenzaFileName } from "./artifact/cadenzaFileName.ts";
export { attachFiles } from "./artifact/attached.ts";
export { Attaching, type AttachPlace, type PickedFile } from "./artifact/attaching.ts";
export { attachNote, attachWords, fileState, spokenFiles, whyFailed } from "./artifact/attachWords.ts";
export { artifactsBody, artifactsText, attachable, attachArtifactWords, keptArtifacts, MAX_ARTIFACTS } from "./artifact/attachArtifacts.ts";
export type { KeptArtifact } from "./artifact/attachArtifacts.ts";
export { countFiles, fileIds, isVideoFile, keptFiles, keptOf, queuedOf } from "./artifact/keptFiles.ts";
export type { AttachedFile, KeptFile, QueuedFile } from "./artifact/keptFiles.ts";
export { DELETE_TEXT, deleteArtifact, deleteMessage, showDeleted, type Deleted } from "./artifact/remove.ts";
export { deleteDraft, draftRowText, renameDraft } from "./artifact/draftRow.ts";
export { draftKey, UnsavedDrafts } from "./artifact/unsavedDrafts.ts";
export { isRefused, saveUnsaved, unsavedWords } from "./artifact/saveUnsaved.ts";
export { SaveAgain } from "./artifact/saveAgain.ts";
export { addsVersion, DRAFT_REQUEST_WAIT_MS, DraftHold } from "./artifact/drafts.ts";
export { DraftConflict, draftConflictWords, DraftMoved } from "./artifact/draftTexts.ts";
export { openDraft } from "./artifact/openDraft.ts";
export type { DraftChoice, DraftText } from "./artifact/draftTexts.ts";
export { moveDraft } from "./artifact/moveDraft.ts";
export { isGone, sameText } from "./artifact/draftTexts.ts";
export { drawingPicture, isDrawingFile } from "./artifact/noteFiles.ts";
export { mergeNote } from "./artifact/noteMerge.ts";
export { PLACE_EVENT, placeAt, placeMoved, readingLine, type Place as ReadingPlace } from "./artifact/readingLine.ts";
export { NoteHold } from "./artifact/noteHold.ts";
export { ownWork } from "./library/ownWork.ts";
export { whileSignedIn } from "./artifact/whileSignedIn.ts";
export { NoteWaits, type NoteHoldState, type NoteSaved, type OldDraft } from "./artifact/noteHoldState.ts";
export { showAhead, type NoteEditorText } from "./artifact/noteShow.ts";
export { accessLine, copyWaitLine, noteStatusWords, noteWords, oldDraftLine, versionLine } from "./artifact/noteWords.ts";
export type { NoteStrip } from "./artifact/noteWords.ts";
export { MEMBER_SAVE_AFTER_MS, NoteClosed, noteOwner, noteWaiting, type NoteOwner } from "./artifact/memberNote.ts";
export { onceSeen, type InFront } from "./artifact/onceSeen.ts";
export { answerParts, answerSummary, artifactCards, type AnsweredCard } from "./artifact/cards.ts";
export { isAnothers, mayChange, onlyYou, unknownOwner, writersOf, type Who } from "./artifact/authors.ts";
export { followSessions } from "./artifact/followSessions.ts";
export { watchReaders, type ReadersWatch } from "./artifact/readers.ts";
export { askServer, askServerHas, askVersion, heardFeatures, heardHas, serverHas, whenServerSays } from "./serverFeatures.ts";
export { forgetPictures, pictureToast, pictureWords, readPictures, savePictures, sharpChoice } from "./pictures.ts";
export { pngSize, sharpPng } from "./sharpPng.ts";
export { changesBody, correctedReplies, describeSpot, pinnedReplies, postParts, spotOnPart } from "./artifact/spots.ts";
export type { PostPart } from "./artifact/spots.ts";
export {
  commentButtonName,
  commenting,
  commentSaid,
  commentsOn,
  wordsListed,
  draftSpot,
  hasReader,
  headingCounts,
  headingLabels,
  isPicture,
  placeName,
  samePart,
} from "./artifact/commenting.ts";
export type { CommentPlace } from "./artifact/commenting.ts";
export { searchName, textHas } from "./library/searchWords.ts";
export {
  pageOfPart,
  pagesOf,
  parsePlace,
  addressPlace,
  placeFromQuery,
  placeSearch,
  placeOfSpot,
  placeTarget,
  postPages,
  queryWithPlace,
} from "./artifact/pages.ts";
export type { AddressPlace, PageEntry, PagePlace } from "./artifact/pages.ts";
export {
  commentsWait,
  correctionArrived,
  holdsWords,
  keepWhileSending,
  lastTry,
  sameWords,
  sendWords,
  stillThere,
  TakenBackError,
  wordsKey,
  writingOn,
  written,
} from "./artifact/unsent.ts";
export type { Once, Unsent, Words } from "./artifact/unsent.ts";
export { countWaiting, leavingWords } from "./artifact/leaving.ts";
export { askedOn, askedText, barOf, commentsElsewhere, placeOf, shownIn, spotsOf, stepOpen, waitingElsewhere } from "./questions/order.ts";
export type { Asked, AskedSpot, Place } from "./questions/order.ts";
export { followQuestions, stepFrom, type SeenCard } from "./questions/inView.ts";
export {
  answerBody,
  arrivedSpots,
  canSend,
  changeWaiting,
  commentPart,
  commentWords,
  commentsOf,
  dropComment,
  endSpotTry,
  keepComment,
  keepSpotDraft,
  leftWords,
  moveSpotDraft,
  onSpots,
  openProposals,
  queueAnswer,
  queueApprovals,
  queueRecommended,
  recommendedRest,
  settleSpots,
  spotDraft,
  spotOnce,
  takeOut,
  undoableApprovals,
  undoApprovals,
  waitingAnswer,
} from "./questions/queue.ts";
export { begunComments, begunSpot, type BegunComment } from "./questions/queue.ts";
export type { ProposalDecision, QueuedComment, WordsStore } from "./questions/queue.ts";
export { filesMayWait, onDevice, sendQueue, settleSend, waitingNow, type Pressed, type ReviewDecision } from "./questions/send.ts";
export {
  approvedLine,
  askedLine,
  commentsElsewhereLine,
  doneLine,
  elsewhereLine,
  namesOf,
  notSentLine,
  questionWords,
  recommendedNote,
  sendsLine,
  sentLine,
  togetherLine,
  tooMuchLine,
  waitingLine,
  withdrawnLine,
} from "./questions/wording.ts";
export { UnsentMarks } from "./artifact/unsentMarks.ts";
export { answerWords, notPickedUp, readersLine } from "./artifact/wording.ts";
export { MARKS, cellsData, cellsOf, cellsProblem, cellText, emptyCells, noCells, pasteCells, readCells } from "./templates/cells.ts";
export type { Cells } from "./templates/cells.ts";
export { keepsPaper } from "./templates/blockLook.ts";
export {
  blockOf,
  cardsOf,
  changeOf,
  diffLines,
  fileName,
  isBuiltinBlock,
  isRow,
  linesOf,
  ownValues,
  partsOfEntry,
  rowsOf,
  said,
  SAMPLES,
} from "./templates/sketch.ts";
export type { Part, Row } from "./templates/sketch.ts";
export { chartShape, inline, nodesOf, textLines } from "./templates/sketchText.ts";
export { entryName, groupName, partName, plainName, typeName } from "./templates/words.ts";
export { artifactCrumbs, artifactMeta, isOwnArtifact, isYours, olderPlace } from "./artifact/heading.ts";
export { copyLine, haveLine, isSavedCopy, watchOriginal, type Original } from "./artifact/origin.ts";
export { exportTitle, newerLine, versionOnScreen, versionTabs, workVersion } from "./artifact/versions.ts";
export { olderVersion, putBackWords, putVersionBack, type OlderVersion } from "./artifact/putBack.ts";
export type { Crumb } from "./artifact/heading.ts";
export { prefixLine, wrapSelection, type Edit } from "./artifact/markdown-edit.ts";
export { markdownBlocks } from "./artifact/markdown-preview.ts";
export type { MdBlock, Span } from "./artifact/markdown-preview.ts";
export { cadenzaFile, fileKind, uploadProblem, uploadTitle } from "./artifact/uploads.ts";
export { AGENTS_EDIT, agentsEditChangedMessage, agentsEditOf, agentsEditTitle } from "./settings/agentsEdit.ts";
export { ACCESS_LEVELS, levelChangedMessage, levelTitle, narrowingNote } from "./settings/levels.ts";
export { AGENTS_ARCHIVE } from "./settings/archiving.ts";
export {
  CLI_INSTALL,
  codeComplete,
  loginCommands,
  machineLine,
  machineOnline,
  muteFor,
  muteLine,
  normalizeCode,
  pairFromLink,
  sessionLine,
  sessionsOn,
  shortPath,
} from "./settings/machines.ts";
export { grantRemovedMessage, grantedArtifacts, groupGrants, muteName, requestLine } from "./settings/permissions.ts";
export { homePasswordControl } from "./settings/homePassword.ts";
export { newestOnly } from "./newestOnly.ts";
export { SettingsStore, settingsEvent } from "./settings/store.ts";
export { serverAdminUrl, visibleSettings, type VisibleSettings } from "./settings/visible.ts";
export { capabilitiesOf, signInTitle, type Capabilities } from "./sources/capabilities.ts";
export {
  changeNotificationSettings,
  KIND_SWITCHES,
  privateTitlesLine,
  privateTitlesWait,
  quietLine,
  quietTimeError,
  settingsToast,
  timesLeft,
  withQuietHours,
} from "./notifications/preferences.ts";
export type { TypedTimes } from "./notifications/preferences.ts";
export { deviceKind } from "./notifications/deviceKind.ts";
export { RELAY_HANDLE_RENEW_BEFORE_MS, RELAY_HANDLE_TTL_MS } from "./notifications/relay.ts";
export { relayDeviceToken, relayHandleRequest, relayNotification, relayProbeUrl, sharedOriginal } from "./notifications/relay.ts";
export type { PhoneOS } from "./notifications/relay.ts";
export type { SettingsState } from "./settings/store.ts";
export { BOX_ROWS } from "./library/boxKeys.ts";
export { waitingWords, type Waits } from "./library/boxes.ts";
export {
  ALSO_OPTIONS,
  GROUP_OPTIONS,
  NO_FILTERS,
  WHO_OPTIONS,
  clipSearch,
  hasBoxes,
  isFiltered,
  menuFilterCount,
  toggleAlso,
} from "./library/filters.ts";
export type { GroupBy, LibraryFilters } from "./library/filters.ts";
export { buildSections, rowOrder } from "./library/sections.ts";
export type { OlderSessions, Section, SessionBlock } from "./library/sections.ts";
export { emptyText, filterTags, removeTag, resultCount } from "./library/filterWords.ts";
export { agentInitials, rowLabel, rowWhat, shortAgo, shortSession, signedOutOf, tabTitle } from "./library/wording.ts";
export { accessLabel, foundVersion, isOwn, onlyInvited, publicSign, rowLine, rowNeed, rowThumb, rowVerdict } from "./library/rowkind.ts";
export type { RowItem } from "./library/rowkind.ts";
export { archivedLine, sawArchived } from "./library/archived.ts";
export { endsRecent, stillReading } from "./library/view.ts";
export {
  EMPTY_FILTER,
  filterCount,
  isFiltering,
  pick,
  removeSourceTag,
  resultLine,
  sourceEmptyText,
  sourceFilterTags,
} from "./library/sourceFilter.ts";
export type { FilterNames, LibraryFilter, Where } from "./library/sourceFilter.ts";
export { libraryRows } from "./library/rows.ts";
export type { LibraryRow, LibraryRowOptions, SourceLibrary } from "./library/rows.ts";
export { rowAccessibleLabel, rowStatus } from "./library/status.ts";
export { SourcesLibraryStore } from "./library/sourcesStore.ts";
export { noAnswerText } from "./library/starTaps.ts";
export type { StarEnd } from "./library/starTaps.ts";
export type { SourcesLibraryState } from "./library/sourcesState.ts";
export type { KeptLibraries, KeptLibrary } from "./library/sourceLibrary.ts";
export { HOSTED_LINK_HOST, HOSTED_URL, isHostedAddress, sourceId } from "./sources/address.ts";
export {
  addSource,
  orderSources,
  parseSources,
  markRemovedElsewhere,
  removeSource,
  renameSource,
  serializeSources,
  sourceForUrl,
  sourceHint,
} from "./sources/sources.ts";
export type { Source } from "./sources/sources.ts";
export { checkServerUrl } from "./sources/url.ts";
export { isLanHost } from "./sources/hosts.ts";
export { fileLink } from "./artifact/memberFile.ts";
export { doorUrl, looksLikeLink, parseAppLink, webUrl } from "./links/appLink.ts";
export { APP_REDIRECT, createPkce, exchangeCode, needsRefresh, readSignInReturn, refreshTokens, signInUrl } from "./signin/appSignIn.ts";
export { CODE_LENGTH, codeDigits, codeSentTo, resendLabel } from "./signin/emailCode.ts";
export { needsFreshSignIn, signInAgain } from "./signin/freshSignIn.ts";
export type { Tokens } from "./signin/appSignIn.ts";
export {
  byClientKind,
  DEVICE_POLL_MS,
  DeviceRefusedError,
  cancelApproval,
  newInstallId,
  approveFacts,
  pendingDetail,
  pendingLine,
  refusalText,
  requestApproval,
  trustedLine,
  waitForApproval,
} from "./devices/approval.ts";
export type { DeviceSignIn } from "./devices/approval.ts";
export {
  deviceSubtitle,
  issuerProblem,
  linkToken,
  looksLikeEmail,
  parseDomains,
  securityEntryDetail,
  securityEntryText,
  signinButtons,
} from "./signin/wording.ts";
export {
  addressOf,
  newCopySync,
  ownLink,
  copiesTitle,
  personCopies,
  personCopy,
  sendVia,
  shareRows,
  shareVersions,
  viaChoice,
} from "./sharing/destinations.ts";
export type { CopyWords, ShareRow, ShareSource } from "./sharing/destinations.ts";
export { watchShareCopies, type ShareCopies, type ShareCopiesWatch } from "./sharing/watchCopies.ts";
export { holdsOnlyQuestions, rowHoldsOnlyAQuestion } from "./sharing/questions.ts";
export {
  answeredLine,
  closedWords,
  givenLine,
  invitationWords,
  invitedTo,
  leaveOriginal,
  leaveWords,
  membershipOf,
  needsUpdate,
  sharedOut,
  topLine,
  type WhoIsIn,
  watchCount,
  watchMembership,
  type Membership,
} from "./sharing/originals.ts";
export { traceDays, traceWords } from "./sharing/trace.ts";
export { fromLabel, isOriginal, lineParts, nameOf, peopleLine, wrapLine } from "./sharing/theirRow.ts";
export { comingIn, mentionsChanged } from "./sharing/cameIn.ts";
export { arrivals, letYourselfIn, removeReceived, type Arrival } from "./sharing/received.ts";
export {
  agentLinkLine,
  agentLinks,
  agentPublishing,
  agentPublishWords,
  agentsPublished,
  agentSwitchLabel,
  onAgentsPublish,
  removeAgentLinkAsk,
} from "./sharing/agentPublishing.ts";
export { connectSources, connectionEnded } from "./sharing/connectSources.ts";
export { reasonProblem, reportCopy, versionIn, type CopyToReport } from "./sharing/report.ts";
export {
  endLine,
  hostCan,
  type HostCan,
  resetPageAsk,
  OLD_HOST,
  pageLine,
  pagePlace,
  pagesCount,
  pageState,
  pageStateLabels,
  pageStateLine,
  inForceLine,
  pageTitle,
  publicPages,
  syncHint,
  renewPage,
  setPage,
  unanswered,
  unpublishWords,
} from "./sharing/publicPages.ts";
export { publishedHint, publishedOrNot, setPublished, unpublishedLine } from "./sharing/unpublish.ts";
export { choicesLine, endsAfter, holdsLine, PAGE_ENDS, Publisher, publishPlaces } from "./sharing/publish.ts";
export type { PageChoices, PageDays, PublishPlace } from "./sharing/publish.ts";
export { firstShareWords, neverShared } from "./sharing/firstShare.ts";
export {
  beginLinkCopy,
  cameBy,
  deleteShareLink,
  linkAddress,
  readLinkAddress,
  linkHolds,
  LinkMaker,
  renewShareLink,
  roleLabel,
  setShareLink,
  SHARE_START,
  shareChoicesLine,
  shareLinkLabels,
  shareLinkLine,
  shareLinks,
  shareLinkState,
  shareLinkStateLine,
  shareLinkTitle,
  staysLine,
  type ShareChoices,
  type ShareRole,
} from "./sharing/shareLinks.ts";
export {
  giveOriginal,
  linkToRenew,
  oneGiven,
  onePersonRoom,
  outCount,
  personKey,
  removePersonWords,
  setSharePerson,
  sharedName,
  sharedPersonLine,
  watchSharing,
  type OneGiven,
  type SharingWatch,
} from "./sharing/sharePeople.ts";
export { FINISH_FIRST, finishFirst, shareAgain } from "./sharing/shareAgain.ts";
export { dayOf, keptName, knowsNames, madeFrom, NAME_RULE, usedBeforeLine, wasLine } from "./names/names.ts";
export { NameChoice, type NameChoiceState } from "./names/nameChoice.ts";
export { NameLine } from "./names/nameLine.ts";
export { initials } from "./names/initials.ts";
export { offerLine, PeopleOffers, unchosenPeople } from "./names/offers.ts";
export { readRecipient, validEmail, validHandle } from "./sharing/recipient.ts";
export {
  copiesNotSentLine,
  copiesSentCount,
  copiesSentLine,
  hasEmails,
  latelyGivenTo,
  accountFirstLine,
  limitLine,
  sendCopies,
  openInviteLine,
  sendLabel,
  tellPeople,
  type SendResult,
} from "./sharing/sendCopies.ts";
export { fullLine, PeopleList, peoplePlaceholder, TELL_PEOPLE, type PersonBox, type Selected } from "./people/peopleList.ts";
export {
  NO_TOLD_AFTER_MS,
  connectionLine,
  copyWhere,
  looksLikeWarning,
  personLabel,
  agentReasonNote,
  publishAnswerLine,
  publishRequestLine,
  receivedLine,
  removeCopyAsk,
  removeHostAsk,
  sharedLine,
  receivedTitle,
  undoneLateLine,
} from "./sharing/wording.ts";
export { canUndoAnswer, publishDecision, publishPages, publishScope, shareAnswerLine } from "./sharing/requests.ts";
export { receivedItems, shareEvent, shareRequests } from "./sharing/waiting.ts";
export {
  SYNC_OFF,
  asksWhose,
  fetchSynced,
  isRemoved,
  joinStamps,
  knowSources,
  newerStamps,
  notificationValues,
  parseSyncChoice,
  sourceEntries,
  stampChanges,
  stampOwnChanges,
  syncCategory,
  syncNotifications,
} from "./sync/settingsSync.ts";
export type { JoinMode, Stamps, SyncCategory, SyncChoice, SyncedSource, Values } from "./sync/settingsSync.ts";
export { forgetSource } from "./recent/forgetSource.ts";
export { RECENT_KEY, artifactOpened, linkOpened, parseRecent, rememberOpened, serializeRecent, sharedKey } from "./recent/recent.ts";
export { recentLabel, recentLine, recentMatching, recentTitle, recentWhen } from "./recent/listWords.ts";
export { recentItem, rowNewLabel } from "./recent/wording.ts";
export type { RecentEntry } from "./recent/recent.ts";
export { RecentStore, type RecentState } from "./recent/store.ts";
export { forgetPerson } from "./recent/forgetPerson.ts";
export { retryDelay } from "./retry.ts";
export { ofSignedIn } from "./sources/signedIn.ts";
export { mentionPattern, mentionPeople, mentionProse } from "./sharing/mentionPattern.ts";
export { pendingUsage, watchUsage, type UsageView } from "./accounts/usage.ts";
