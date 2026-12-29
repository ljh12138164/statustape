import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import { Check, ChevronDown, Globe } from "lucide-react";
import {
  LOCALE_CONFIGS,
  LOCALE_COOKIE_NAME,
  LOCALE_STORAGE_KEY,
  localizePath,
  SUPPORTED_LOCALES,
  type SupportedLocale,
} from "@/i18n/locales";

interface Props {
  locale: SupportedLocale;
  strippedPath: string;
  label: string;
}

export function LocaleSwitcher({ locale, strippedPath, label }: Props) {
  const current = LOCALE_CONFIGS[locale];

  const onSelect = (target: SupportedLocale) => {
    try {
      localStorage.setItem(LOCALE_STORAGE_KEY, target);
      document.cookie = `${LOCALE_COOKIE_NAME}=${target};path=/;max-age=31536000;SameSite=Lax`;
    } catch {
      // ignore
    }
    window.location.href = localizePath(strippedPath, target);
  };

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <button type="button" className="st-btn" aria-label={label}>
          <Globe size={14} />
          <span>{current.shortLabel}</span>
          <ChevronDown size={13} />
        </button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className="st-menu-content" align="end" sideOffset={6}>
          {SUPPORTED_LOCALES.map((code) => {
            const cfg = LOCALE_CONFIGS[code];
            return (
              <DropdownMenu.Item
                key={code}
                className="st-menu-item"
                onSelect={() => onSelect(code)}
              >
                <span>{cfg.nativeLabel}</span>
                {code === locale && <Check size={13} />}
              </DropdownMenu.Item>
            );
          })}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}
