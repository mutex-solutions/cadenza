// In a test nothing slides and React Native's mock of Modal never says that it opened: every sheet and every screen of the
// system opens at once. modalTurns.test.ts and SheetModal.test.tsx test the turns themselves.
import type { modalTurns as real } from "../lib/modalTurns";

export const modalTurns: Pick<typeof real, "join" | "system"> = {
  join: (sheet) => {
    let is = false;
    const want = (open: boolean) => {
      if (open !== is) sheet.show((is = open));
    };
    return { sheet, want, shown: () => undefined, gone: () => undefined, leave: () => undefined };
  },
  system: (open) => open(),
};
