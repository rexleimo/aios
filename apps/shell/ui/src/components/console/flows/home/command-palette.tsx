'use client';

import { useEffect, useState, type ComponentType } from 'react';
import { Search } from 'lucide-react';
import { useT } from '../../../../i18n/provider';
import { Input, Modal } from '../../console-ui';

type NavItem = { id: string; icon: ComponentType<{ size?: number; className?: string }>; label: string; title: string; view?: string; sub?: string };

export function CommandPalette({
  items,
  navigate,
}: {
  items: readonly NavItem[];
  navigate: (view: string, sub?: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');

  useEffect(() => {
    const onShortcut = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setOpen(true);
      }
    };
    window.addEventListener('keydown', onShortcut);
    return () => window.removeEventListener('keydown', onShortcut);
  }, []);

  function close() {
    setOpen(false);
    setQuery('');
  }

  return (
    <Modal
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) setQuery('');
      }}
      title={t('shell.commandTitle')}
      description={t('shell.commandDescription')}
    >
      <div className="relative">
        <Search size={15} className="pointer-events-none absolute top-3 left-3 text-rex-text-muted" />
        <Input
          autoFocus
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder={t('shell.commandPlaceholder')}
          aria-label={t('shell.commandPlaceholder')}
          className="pl-9"
        />
      </div>
      <div className="mt-4 space-y-1">
        {items
          .filter((item) => `${item.label} ${item.title}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()))
          .map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => {
                navigate(item.view ?? item.id, item.sub);
                close();
              }}
              className="flex w-full items-center gap-3 rounded-none px-3 py-3 text-left text-sm hover:bg-[var(--rw-recessed,var(--color-rex-panel))] focus-visible:outline-2 focus-visible:outline-rex-cyan"
            >
              <item.icon size={16} className="text-rex-cyan" />
              <span>{item.label}</span>
              <span className="ml-auto text-xs text-rex-text-muted">{item.title}</span>
            </button>
          ))}
      </div>
    </Modal>
  );
}
