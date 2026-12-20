import { defineConfig, globalIgnores } from "eslint/config";
import nextPlugin from "@next/eslint-plugin-next";
import reactHooks from "eslint-plugin-react-hooks";
import tseslint from "typescript-eslint";

// Composed by hand: eslint-config-next pulls in React, import and jsx-a11y
// plugins that do not support ESLint 10.
const eslintConfig = defineConfig([
  nextPlugin.configs["core-web-vitals"],
  reactHooks.configs.flat.recommended,
  tseslint.configs.recommended,
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts"]),
]);

export default eslintConfig;
