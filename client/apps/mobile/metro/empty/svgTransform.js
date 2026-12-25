// In place of react-native-svg's two readers of transform text (metro/leaveOut.js).
module.exports = {
  parse() {
    throw new Error(
      "This app leaves out react-native-svg's transform text: draw the shape where it belongs, or remove the rule in metro/leaveOut.js.",
    );
  },
};
