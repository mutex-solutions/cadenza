// What calls to the server need after the first screen: the addresses of those it doesn't make, and which servers an
// offline device may still reach. It comes beside the first file that loads later (untilLoaded).
import { mayTry } from "@cadenza/app-state/web";
import { laterEndpoints } from "@cadenza/app-transport/laterApi";
import { addEndpoints } from "@cadenza/app-transport/startClient";
import { learnNear } from "./noWayTo.ts";

export function addLaterCalls(): void {
  addEndpoints(laterEndpoints);
  learnNear(mayTry);
}
