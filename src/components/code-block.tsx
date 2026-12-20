"use client";

import { Highlight } from "prism-react-renderer";
import { cssVarTheme } from "@/lib/prism-theme";
import { cx } from "./ui";

export interface CodeLine {
  number?: number;
  current?: boolean;
}

/**
 * Syntax-highlighted code that follows the light/dark theme. The whole snippet
 * is tokenized at once so multi-line constructs highlight correctly, then split
 * back into lines for numbering and current-line emphasis.
 */
export function CodeBlock({
  code,
  language,
  lines,
  className,
}: {
  code: string;
  language: string;
  lines?: CodeLine[];
  className?: string;
}) {
  return (
    <Highlight code={code} language={language} theme={cssVarTheme}>
      {({ tokens, getLineProps, getTokenProps }) => (
        <pre className={cx("overflow-x-auto bg-code-bg font-mono text-[12.5px] leading-[22px]", className)}>
          {tokens.map((line, i) => {
            const meta = lines?.[i];
            const { className: lineClass, style: lineStyle, ...lineProps } = getLineProps({ line });
            return (
              <div
                key={i}
                {...lineProps}
                style={{ ...lineStyle, backgroundColor: undefined }}
                className={cx(
                  lineClass,
                  "flex min-w-max border-l-[3px] pr-4",
                  meta?.current ? "border-code-current-border bg-code-current" : "border-transparent",
                )}
              >
                {lines && (
                  <span
                    className={cx(
                      "w-12 shrink-0 pr-4 text-right select-none",
                      meta?.current ? "font-semibold text-accent" : "text-code-gutter",
                    )}
                  >
                    {meta?.number || ""}
                  </span>
                )}
                <span className={cx(!lines && "pl-4")}>
                  {line.map((token, key) => {
                    const { className: tokenClass, ...rest } = getTokenProps({ token });
                    return <span key={key} {...rest} className={tokenClass} />;
                  })}
                </span>
              </div>
            );
          })}
        </pre>
      )}
    </Highlight>
  );
}
