// ESLint for the client workspace: the TypeScript half of the code guidelines
// (CONTRIBUTING.md). Import boundaries are checked by dependency-cruiser
// (.dependency-cruiser.cjs), sizes by `cadenza-check size`, formatting by
// Prettier.
import js from "@eslint/js";
import comments from "@eslint-community/eslint-plugin-eslint-comments/configs";
import jsxA11y from "eslint-plugin-jsx-a11y";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

const askedInOnePlace = {
  selector: "CallExpression[callee.property.name='call'][arguments.0.value='version']",
  message: "Ask a server what it is with readVersion or askVersion of @cadenza/app-state.",
};
const keysDecidedInOnePlace = "Whether a source offers keys: ask with askKeys, then read keysKnown (@cadenza/app-state/keys/switch).";

export default tseslint.config(
  {
    ignores: [
      "**/node_modules/**",
      "**/dist/**",
      "**/.expo/**",
      "**/build/**",
      "apps/mobile/android/**",
      "apps/mobile/ios/**",
      "**/*.gen.ts",
      // Servers of a browser run come and go here while lint walks the tree.
      "e2e/.tmp/**",
      // What a browser run leaves: traces hold the scripts of the pages it opened.
      "e2e/test-results/**",
    ],
  },
  { linterOptions: { reportUnusedDisableDirectives: "error" } },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  comments.recommended,
  {
    rules: {
      // A lint disable says why on the same line.
      "@eslint-community/eslint-comments/require-description": "error",
      "@typescript-eslint/no-explicit-any": "error",
      // `!` needs a disable comment that says why it is safe.
      "@typescript-eslint/no-non-null-assertion": "error",
      "@typescript-eslint/no-unused-vars": ["error", { argsIgnorePattern: "^_", varsIgnorePattern: "^_" }],
      "no-empty": ["error", { allowEmptyCatch: false }],
    },
  },
  {
    files: ["**/*.tsx"],
    ...jsxA11y.flatConfigs.recommended,
  },
  {
    files: ["**/*.{ts,tsx}"],
    plugins: { "react-hooks": reactHooks },
    rules: {
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "error",
    },
  },
  {
    files: [
      "apps/web/src/app/shell/**/*.{ts,tsx}",
      "apps/web/src/features/library/**/*.{ts,tsx}",
      "apps/web/src/features/artifact/{useArtifactView,useRetryWhenBack,useShownPost,questions/useQuestions}.ts",
    ],
    rules: {
      "react-hooks/set-state-in-effect": "error",
      "react-hooks/set-state-in-render": "error",
      "react-hooks/static-components": "error",
      "react-hooks/use-memo": "error",
    },
  },
  {
    // People read only our own words: errorLine shows a PlainError or the server's error as it is, and of any other a
    // plain sentence. An error only for us starts in lower case.
    files: ["apps/{web,mobile}/src/**/*.{ts,tsx}", "packages/{app-state,app-transport,ui-web}/src/**/*.{ts,tsx}"],
    ignores: ["**/*.test.{ts,tsx}", "**/test/**", "**/*.fake.ts"],
    rules: {
      "no-restricted-syntax": [
        "error",
        {
          selector: "NewExpression[callee.name='Error']:not([arguments.0.value=/^[a-z]/], [arguments.0.quasis.0.value.raw=/^[a-z]/])",
          message: "Throw a PlainError with a sentence people can read, or start the text in lower case when it is only for us.",
        },
        {
          selector:
            "ConditionalExpression[test.operator='instanceof'][test.right.name='Error'] > MemberExpression[property.name='message']",
          message: "Show an error with errorLine: the raw text of the phone or the browser is not for people.",
        },
        {
          selector: "LogicalExpression[left.operator='instanceof'][left.right.name='Error'] > MemberExpression[property.name='message']",
          message: "Show an error with errorLine: the raw text of the phone or the browser is not for people.",
        },
      ],
    },
  },
  {
    // Tests may assert that a query found something with `!`: a wrong guess
    // fails the test, which is the point.
    files: ["**/*.test.{ts,tsx}", "**/test/**", "**/e2e/**"],
    rules: { "@typescript-eslint/no-non-null-assertion": "off" },
  },
  {
    // An answer that comes late must not undo a newer one, and a failure counts too: one place sees to both.
    files: ["apps/**/*.{ts,tsx}", "packages/**/*.{ts,tsx}"],
    ignores: ["**/*.test.{ts,tsx}", "**/test/**", "packages/app-state/src/serverFeatures.ts"],
    rules: {
      "no-restricted-syntax": [
        "error",
        askedInOnePlace,
        // The answer to one question may be older than what is known: nobody looks for keys in it.
        { selector: "CallExpression[callee.property.name] > Literal.arguments[value='agent-keys-v3']", message: keysDecidedInOnePlace },
        { selector: "ArrayExpression > Literal[value='agent-keys-v3']", message: keysDecidedInOnePlace },
        { selector: "ImportSpecifier[imported.name=/^(whenHeard|lastHeard|lastAnswer)$/]", message: keysDecidedInOnePlace },
      ],
    },
  },
  {
    // They load with the screens about keys and nowhere else.
    files: ["apps/**/*.{ts,tsx}", "packages/**/*.{ts,tsx}", "services/**/*.ts", "tools/**/*.ts"],
    ignores: ["packages/key-card/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              regex: "^(@hpke/|@noble/|mlkem($|/))",
              message: "Only @cadenza/key-card checks and seals requests for a key.",
            },
          ],
        },
      ],
    },
  },
  {
    files: ["packages/app-state/src/keys/switch.ts"],
    rules: { "no-restricted-syntax": ["error", askedInOnePlace] },
  },
  {
    // With one such import Playwright loads no spec at all, and no browser test runs.
    files: ["e2e/specs/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          paths: [
            {
              name: "@cadenza/app-state",
              message: "Node can't load its index. Compare with the server and the page, or import an entry of its own.",
            },
          ],
        },
      ],
    },
  },
  {
    // Playwright fixtures pass values on with a function named `use`, and a
    // fixture that needs no other fixture takes `{}`: neither is React.
    files: ["e2e/**"],
    rules: { "react-hooks/rules-of-hooks": "off", "no-empty-pattern": "off" },
  },
  {
    files: ["**/*.{js,mjs,cjs}", "**/vite.config.ts", "**/vitest.config.{ts,mts}"],
    languageOptions: { globals: { ...globals.node } },
  },
  {
    // Maestro runs these host-side scripts with its own globals (maestro,
    // http) and the flow's env.
    files: ["apps/mobile/e2e/**/*.js"],
    languageOptions: {
      globals: {
        maestro: "readonly",
        http: "readonly",
        json: "readonly",
        output: "readonly",
        API_URL: "readonly",
        OWNER_TOKEN: "readonly",
        PEOPLE_API: "readonly",
        PEOPLE_TOKEN: "readonly",
        PEOPLE_OWNER: "readonly",
        MAIL_URL: "readonly",
        EMAIL: "readonly",
        NAME: "readonly",
        TITLE: "readonly",
        WANT: "readonly",
      },
    },
  },
  {
    files: ["apps/web/public/sw.js"],
    languageOptions: { globals: { ...globals.serviceworker } },
  },
  {
    files: ["apps/web/public/config.js", "apps/web/public/start.js"],
    languageOptions: { sourceType: "script", globals: { ...globals.browser } },
  },
  {
    files: ["apps/mobile/**/*.js"],
    languageOptions: { sourceType: "commonjs" },
    rules: { "@typescript-eslint/no-require-imports": "off" },
  },
);
