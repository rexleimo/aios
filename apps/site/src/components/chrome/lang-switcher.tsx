'use client'

import { Globe, Check } from 'lucide-react'
import { DropdownMenu, Button } from 'wild-ui'
import { LANG_NAMES, LOCALES, localeHref } from '../../lib/site-config'
import type { Locale } from '../../lib/site-types'

export function LangSwitcher({
  locale,
  suffix = '',
  availableLocales,
}: {
  locale: Locale
  suffix?: string
  availableLocales?: readonly Locale[]
}) {
  const allowed =
    availableLocales && availableLocales.length > 0 ? availableLocales : LOCALES

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger render={<Button variant="outline" size="sm" aria-label={LANG_NAMES[locale]} />}>
        <Globe className="h-3.5 w-3.5" />
        <span className="hidden sm:inline">{LANG_NAMES[locale]}</span>
      </DropdownMenu.Trigger>
      <DropdownMenu.Content align="end">
        {LOCALES.map((loc) => {
          const exists = allowed.includes(loc)
          const target = exists
            ? localeHref(loc, suffix)
            : localeHref(
                loc,
                suffix.startsWith('blog')
                  ? 'blog'
                  : suffix.startsWith('docs')
                    ? 'docs'
                    : '',
              )
          return (
            <DropdownMenu.Item
              key={loc}
              onClick={() => {
                window.location.href = target
              }}
            >
              <span className="flex w-full items-center justify-between gap-3">
                <span>{LANG_NAMES[loc]}</span>
                {loc === locale ? <Check className="h-3.5 w-3.5" /> : null}
              </span>
            </DropdownMenu.Item>
          )
        })}
      </DropdownMenu.Content>
    </DropdownMenu.Root>
  )
}
