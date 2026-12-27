export const notifications = {
  devApp: "Cadenza Dev gets no notifications. Use the Cadenza app for them.",
  pushUnavailableIos: "This server can't send to iPhones yet. Ask its owner to turn on the push relay.",
  relayUnreachable: "Can't reach the push relay from this phone. Check its connection, then open Settings again.",
  pushUnavailableAndroid: "This server can't send to phones yet. Ask its owner to turn on the push relay or Firebase.",
  phoneBlocks: "This phone's own settings block Cadenza's notifications. Allow them there, then come back.",
  phoneSilences: "They arrive without a sound: this phone's own settings make them silent.",
} as const;
