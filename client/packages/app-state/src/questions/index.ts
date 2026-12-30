// What the apps use of an agent's questions: their order, the answers that wait, sending them and the words for it.
export { askedOn, askedText, barOf, commentsElsewhere, placeOf, shownIn, spotsOf, waitingElsewhere } from "./order.ts";
export type { Asked, AskedSpot, Place } from "./order.ts";
export { titleAsks, withoutAskedPart } from "./once.ts";
export { followQuestions, stepTo, type SeenCard } from "./inView.ts";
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
  whileSendingComment,
} from "./queue.ts";
export { begunComments, begunSpot, type BegunComment } from "./queue.ts";
export type { ProposalDecision, QueuedComment, WordsStore } from "./queue.ts";
export { filesMayWait, onDevice, sendQueue, settleSend, waitingNow, waitsStill, type Pressed, type ReviewDecision } from "./send.ts";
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
} from "./wording.ts";
