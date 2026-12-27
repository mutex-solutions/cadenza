import { accessSign } from "@cadenza/app-state";
import type { IconName } from "./icons";

/** The sign beside who can read something: a person, or a person with an agent. A lock while that is not known yet. */
export const signOf = (words: string | undefined): IconName => (words ? accessSign(words).icon : "lock");
