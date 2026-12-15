'use client';

import { useEffect, useRef } from 'react';

interface ProseContentProps {
  html: string;
  copyLabel: string;
  copiedLabel: string;
}

export function ProseContent({ html, copyLabel, copiedLabel }: ProseContentProps) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const container = ref.current;
    if (!container) return;

    const buttons = container.querySelectorAll<HTMLButtonElement>('[data-copy-code]');
    const cleanups: Array<() => void> = [];

    buttons.forEach((button) => {
      button.textContent = copyLabel;
      const handler = () => {
        const code = button.closest('.rex-code-block')?.querySelector('code')?.textContent ?? '';
        navigator.clipboard?.writeText(code).then(() => {
          button.textContent = copiedLabel;
          window.setTimeout(() => {
            button.textContent = copyLabel;
          }, 1500);
        });
      };
      button.addEventListener('click', handler);
      cleanups.push(() => button.removeEventListener('click', handler));
    });

    return () => {
      cleanups.forEach((fn) => fn());
    };
  }, [html, copyLabel, copiedLabel]);

  return <div ref={ref} className="rex-prose" dangerouslySetInnerHTML={{ __html: html }} />;
}
