/** Whether this is the development app (CADENZA_APP_VARIANT=dev in app.config.js), which installs beside the official one. */
import { applicationId } from "expo-application";

export const DEV_APP = applicationId === "solutions.mutex.cadenza.dev";
