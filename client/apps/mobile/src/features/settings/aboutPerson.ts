import { wasLine } from "@cadenza/app-state";
import type { Person } from "@cadenza/app-transport/api";

/** Under a person: their @name, and the one they had until lately. */
export const aboutPerson = (p: Person): string => [p.handle && `@${p.handle}`, wasLine(p)].filter(Boolean).join(" · ");
