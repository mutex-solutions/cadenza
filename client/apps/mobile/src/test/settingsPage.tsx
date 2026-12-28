// A page of a source's settings as the app shows it: inside its source, with a server that answers what it is given.
import { render } from "@testing-library/react-native";
import type { ReactNode } from "react";
import { shellOf } from "./shellSources";
import { InSource, serverOf } from "./source";

export const LOCAL = { mode: "local", server: "0.3.16", legal: {} };
export const PUBLIC = {
  mode: "public",
  server: "0.3.16",
  signup: "invite",
  push: true,
  share_hosts: true,
  signin_methods: ["passkey"],
  legal: {},
};

type At = Omit<Parameters<typeof InSource>[0], "client" | "children">;

export async function showPage(page: ReactNode, answers: Record<string, unknown>, at: At = {}) {
  const { client, call } = serverOf({ version: LOCAL, me: { owner_id: "o", role: "owner", email: "" }, ...answers });
  const { Wrapper, shell, sources } = shellOf([]);
  // Hears what changed on the source, as the live connection tells it.
  const hearing = new Set<(id: string, kind?: string) => void>();
  Object.assign(sources, { onChange: (f: (id: string) => void) => (hearing.add(f), () => hearing.delete(f)) });
  const ui = (
    <Wrapper>
      <InSource client={client} {...at}>
        {page}
      </InSource>
    </Wrapper>
  );
  const view = await render(ui);
  return { client, call, shell, sources, view, tell: (id: string, kind?: string) => hearing.forEach((f) => f(id, kind)) };
}
