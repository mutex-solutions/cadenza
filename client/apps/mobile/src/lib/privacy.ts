import { Linking } from "react-native";

/** The app's privacy policy. The App Store and Google Play want it inside the app, reachable before sign-in. @internal */
export const PRIVACY_URL = "https://github.com/mutex-solutions/cadenza/blob/main/PRIVACY.md";

export const openPrivacyPolicy = () => void Linking.openURL(PRIVACY_URL);
