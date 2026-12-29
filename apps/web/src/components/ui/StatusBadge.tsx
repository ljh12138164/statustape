import { DICT, type CanonicalImpact, type CanonicalStatus } from "@/i18n/dict";
import type { SupportedLocale } from "@/i18n/locales";

interface StatusProps {
  status: string;
  locale: SupportedLocale;
}

export function StatusBadge({ status, locale }: StatusProps) {
  const dict = DICT[locale].statuses;
  const key = (status in dict ? status : "unknown") as CanonicalStatus;
  return (
    <span className="st-badge" data-status={key}>
      <span className="st-dot" data-status={key} />
      <span>{dict[key]}</span>
    </span>
  );
}

interface ImpactProps {
  impact: string;
  locale: SupportedLocale;
}

export function ImpactBadge({ impact, locale }: ImpactProps) {
  const dict = DICT[locale].impacts;
  const key = (impact in dict ? impact : "minor") as CanonicalImpact;
  return (
    <span className="st-badge" data-impact={key}>
      {dict[key]}
    </span>
  );
}
