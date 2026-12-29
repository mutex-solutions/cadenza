import { ApiError, type Client } from "@cadenza/app-transport";

/** Whether this page and its server have two addresses: some browsers then drop the cookie of a sign-in. */
export const twoAddresses = (client: Client) => !!client.baseUrl && new URL(client.baseUrl, location.href).origin !== location.origin;

/** Whether the browser dropped the sign-in the server has just accepted. Asked before the page is left, which would say nothing. */
export const cookieDropped = async (client: Client): Promise<boolean> =>
  twoAddresses(client) &&
  client.call("me").then(
    () => false,
    (e: unknown) => e instanceof ApiError && e.unauthorized && !e.earlier,
  );
