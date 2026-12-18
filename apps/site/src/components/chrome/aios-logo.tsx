export function AiosLogo({
  size = 28,
  className = '',
}: {
  size?: number;
  className?: string;
}) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 36 36"
      width={size}
      height={size}
      aria-hidden="true"
      className={`shrink-0 border-2 border-[var(--rw-strong)] ${className}`.trim()}
    >
      <rect width="36" height="36" fill="#111111" />
      <path
        d="M9.5 27.5 18 9l8.5 18.5"
        fill="none"
        stroke="#ffffff"
        strokeWidth="2.8"
        strokeLinecap="square"
        strokeLinejoin="miter"
      />
      <path
        d="M13 21.5h10"
        fill="none"
        stroke="#ffffff"
        strokeWidth="2.8"
        strokeLinecap="square"
      />
      <rect x="16" y="6.5" width="4" height="4" fill="#ffd43b" />
    </svg>
  );
}
