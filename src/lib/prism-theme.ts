import type { PrismTheme } from "prism-react-renderer";

/**
 * Token colors reference CSS variables (see globals.css), so highlighted code
 * switches between light and dark with the rest of the UI without re-rendering.
 */
export const cssVarTheme: PrismTheme = {
  plain: { color: "var(--tok-plain)", backgroundColor: "transparent" },
  styles: [
    { types: ["comment", "prolog", "doctype", "cdata"], style: { color: "var(--tok-comment)", fontStyle: "italic" } },
    { types: ["keyword", "builtin", "important", "atrule", "selector"], style: { color: "var(--tok-keyword)" } },
    { types: ["string", "char", "attr-value", "regex", "inserted", "template-string"], style: { color: "var(--tok-string)" } },
    { types: ["number", "boolean", "constant", "symbol"], style: { color: "var(--tok-number)" } },
    { types: ["function", "function-variable"], style: { color: "var(--tok-function)" } },
    { types: ["class-name", "maybe-class-name", "tag", "namespace"], style: { color: "var(--tok-class)" } },
    { types: ["punctuation"], style: { color: "var(--tok-punct)" } },
    { types: ["operator", "deleted"], style: { color: "var(--tok-operator)" } },
    { types: ["property", "attr-name", "property-access", "variable", "parameter"], style: { color: "var(--tok-property)" } },
  ],
};
