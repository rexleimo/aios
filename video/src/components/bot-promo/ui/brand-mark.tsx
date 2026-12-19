import React from "react";
import { botColor, wildShadow } from "../theme";

/** Canonical official AIOS mark (apps/site/public/assets/media/aios/mark.svg) with Neo-Brutalist framing. */
export const BrandMark: React.FC<{
  size: number;
  shadow?: 3 | 4 | 6 | 8;
}> = ({ size, shadow = 4 }) => (
  <div
    style={{
      width: size,
      height: size,
      borderRadius: 0,
      background: botColor.ink,
      border: `3px solid ${botColor.ink}`,
      boxShadow: wildShadow(shadow, botColor.yellow),
      display: "flex",
      alignItems: "center",
      justifyContent: "center",
      flexShrink: 0,
      overflow: "hidden",
      boxSizing: "border-box",
    }}
  >
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 36 36"
      role="img"
      aria-label="AIOS"
      width="100%"
      height="100%"
      style={{ display: "block" }}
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
      <path d="M13 21.5h10" fill="none" stroke="#ffffff" strokeWidth="2.8" strokeLinecap="square" />
      <rect x="16" y="6.5" width="4" height="4" fill="#ffd43b" />
    </svg>
  </div>
);
