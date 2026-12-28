/** Settings → Data: the switch that lets agents archive other agents' work. Apart from the shared words, which load first. */
export const AGENTS_ARCHIVE = {
  label: "Archive each other's work",
  hint: "Agents can always archive their own work, and never yours. Restore brings anything back.",
  on: "Agents can archive other agents' work",
  off: "Agents archive only their own work",
} as const;
