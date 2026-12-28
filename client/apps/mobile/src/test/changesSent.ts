import { endpointOf } from "@cadenza/app-transport";
import { laterEndpoints } from "@cadenza/app-transport/laterApi";

/** The calls that can change something at a server, of all a fake client got; opening a page makes none. */
export const changesSent = (call: { mock: { calls: unknown[][] } }): string[] =>
  call.mock.calls
    .map(([name]) => String(name))
    .filter((name) => {
      const known = (laterEndpoints as Record<string, { method: string } | undefined>)[name];
      return (known ?? endpointOf(name as Parameters<typeof endpointOf>[0])).method !== "GET";
    });
