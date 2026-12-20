import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { ServicesProvider } from "../../app/services.tsx";
import { makeServices } from "../../app/test/helpers.tsx";
import { useMe } from "./AccountSettings.tsx";
import { useAdminVersion } from "./useAdminVersion.ts";

/** Replies that the test releases in any order. */
function held() {
  const queue: ((body: unknown) => void)[] = [];
  const reply = () => new Promise<{ body: unknown }>((resolve) => queue.push((body) => resolve({ body })));
  return { queue, reply };
}

describe("account loaders keep the newest reply (review of #215)", () => {
  it("useMe ignores an earlier /api/v1/me that answers after a reload", async () => {
    const h = held();
    const { services } = makeServices({ "GET /api/v1/me": h.reply });
    const wrapper = ({ children }: { children: ReactNode }) => <ServicesProvider value={services}>{children}</ServicesProvider>;
    const { result } = renderHook(() => useMe(), { wrapper });
    await waitFor(() => expect(h.queue).toHaveLength(1));
    act(() => result.current.reload());
    await waitFor(() => expect(h.queue).toHaveLength(2));
    await act(async () => h.queue[1]!({ owner_id: "o1", role: "member", mode: "public" }));
    await waitFor(() => expect(result.current.me?.role).toBe("member"));
    await act(async () => h.queue[0]!({ owner_id: "o1", role: "admin", mode: "public" }));
    expect(result.current.me?.role).toBe("member");
  });

  it("useAdminVersion ignores an earlier /api/v1/version that answers after a reload", async () => {
    const h = held();
    const { services } = makeServices({ "GET /api/v1/version": h.reply });
    const wrapper = ({ children }: { children: ReactNode }) => <ServicesProvider value={services}>{children}</ServicesProvider>;
    const { result } = renderHook(() => useAdminVersion(), { wrapper });
    await waitFor(() => expect(h.queue).toHaveLength(1));
    act(() => result.current.reload());
    await waitFor(() => expect(h.queue).toHaveLength(2));
    await act(async () => h.queue[1]!({ server: "new", signin_methods: ["email"] }));
    await waitFor(() => expect(result.current.version?.server).toBe("new"));
    await act(async () => h.queue[0]!({ server: "old", signin_methods: ["passkey"] }));
    expect(result.current.version?.server).toBe("new");
  });
});
