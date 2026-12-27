/** Expo entry: registers the app's root component. */
import { registerRootComponent } from "expo";
import "./src/app/readAhead";
import App from "./App";
import { addWebCrypto } from "./src/native/webCrypto";

addWebCrypto();
registerRootComponent(App);
