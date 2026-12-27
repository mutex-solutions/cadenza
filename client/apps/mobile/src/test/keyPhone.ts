import type { KeyPhone } from "../features/keys/phone";

/** A phone that unlocks and hides its screen as told, and remembers it. It guards nothing: for tests only. */
export function fakeKeyPhone(answers: { unlock?: Awaited<ReturnType<KeyPhone["unlock"]>>; hides?: boolean } = {}) {
  const asked: string[] = [];
  let hidden = 0;
  const phone: KeyPhone = {
    unlock: async (reason) => {
      asked.push(reason);
      return answers.unlock ?? "unlocked";
    },
    hideScreen: async () => {
      if (answers.hides === false) return undefined;
      hidden += 1;
      let held = true;
      return () => {
        if (held) hidden -= 1;
        held = false;
      };
    },
  };
  return { phone, asked, isHidden: () => hidden > 0 };
}
