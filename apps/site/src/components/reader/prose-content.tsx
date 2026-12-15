"use client";

import { useEffect, useRef } from "react";

export function ProseContent({
  html,
  copyLabel = "Copy",
  copiedLabel = "Copied",
}: {
  html: string;
  copyLabel?: string;
  copiedLabel?: string;
}) {
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    const buttons =
      container.querySelectorAll<HTMLButtonElement>(
        ".rex-code-block button[data-copy-code]"
      );

    const handlers: Array<{ btn: HTMLButtonElement; handler: () => void }> = [];
    const timers: ReturnType<typeof setTimeout>[] = [];

    buttons.forEach((btn) => {
      btn.textContent = copyLabel;
      btn.removeAttribute("data-copied");

      const handler = () => {
        const text =
          btn.closest(".rex-code-block")?.querySelector("pre code")
            ?.textContent ?? "";

        navigator.clipboard?.writeText(text).then(() => {
          btn.textContent = copiedLabel;
          btn.setAttribute("data-copied", "true");

          const timer = setTimeout(() => {
            btn.textContent = copyLabel;
            btn.removeAttribute("data-copied");
          }, 1800);

          timers.push(timer);
        });
      };

      btn.addEventListener("click", handler);
      handlers.push({ btn, handler });
    });

    return () => {
      handlers.forEach(({ btn, handler }) => {
        btn.removeEventListener("click", handler);
      });
      timers.forEach(clearTimeout);
    };
  }, [html, copyLabel, copiedLabel]);

  return (
    <div
      ref={containerRef}
      className="wild-prose"
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}
