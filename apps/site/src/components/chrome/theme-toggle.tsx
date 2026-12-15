"use client";

import { Moon, Sun } from "lucide-react";
import { IconButton } from "wild-ui";
import { useWildSite } from "./wild-provider";
import { UI_STRINGS } from "../../lib/site-config";
import type { Locale } from "../../lib/site-types";

export function ThemeToggle({ locale }: { locale: Locale }) {
  const { scheme, toggleScheme } = useWildSite();
  const t = UI_STRINGS[locale];

  return (
    <IconButton
      variant="outline"
      size="icon"
      aria-label={scheme === "dark" ? t.themeLight : t.themeDark}
      onClick={toggleScheme}
    >
      {scheme === "dark" ? (
        <Sun className="h-4 w-4" />
      ) : (
        <Moon className="h-4 w-4" />
      )}
    </IconButton>
  );
}
