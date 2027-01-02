import { useEffect, useRef, useState } from "react";
import { Check, Copy, ExternalLink, Rss } from "lucide-react";
import { DICT } from "@/i18n/dict";
import { feedHref, localizePath, type SupportedLocale } from "@/i18n/locales";
import {
  formatDuration,
  type ServiceDetailDTO,
} from "@/lib/api";
import { getOfficialFeedUrl, type ServiceMeta } from "@/lib/serviceMeta";
import { ImpactBadge, StatusBadge } from "./StatusBadge";
import { UptimeHeatmap } from "./UptimeHeatmap";

interface Props {
  locale: SupportedLocale;
  meta: ServiceMeta;
  initialDetail: ServiceDetailDTO;
}

export function ServiceDetailWorkspace({ locale, meta, initialDetail }: Props) {
  const t = DICT[locale];
  const [detail, setDetail] = useState<ServiceDetailDTO>(initialDetail);
  const [showAllComponents, setShowAllComponents] = useState(false);
  const [copied, setCopied] = useState(false);
  const [badgeMetric, setBadgeMetric] = useState<"status" | "uptime30d" | "uptime90d">("status");
  const [integTab, setIntegTab] = useState<"json" | "feishu" | "wecom" | "discord">("feishu");
  const [copiedKey, setCopiedKey] = useState<string>("");
  const [liveMsg, setLiveMsg] = useState<string>("");
  const integTabRefs = useRef<Partial<Record<"json" | "feishu" | "wecom" | "discord", HTMLButtonElement | null>>>({});

  useEffect(() => {
    let active = true;
    fetch(`/api/v1/services/${meta.slug}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((fresh: ServiceDetailDTO | null) => {
        if (active && fresh && fresh.service) setDetail(fresh);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [meta.slug]);

  const components = detail.components || [];
  const daily90 = detail.daily_90d || [];
  const incidents = detail.incidents || [];
  const nonOpComponents = components.filter((c) => c.status !== "operational");
  const defaultLimit = 12;
  const canCollapse = nonOpComponents.length > 0 ? components.length > nonOpComponents.length : components.length > defaultLimit;
  const visibleComponents = showAllComponents
    ? components
    : nonOpComponents.length > 0
      ? nonOpComponents
      : components.slice(0, defaultLimit);

  const copyCmd = async () => {
    try {
      await navigator.clipboard.writeText(meta.checkCmd);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // ignore
    }
  };

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      setLiveMsg(isZh ? "已复制到剪贴板" : "Copied to clipboard");
      setTimeout(() => setCopiedKey((prev) => (prev === key ? "" : prev)), 1800);
    } catch {
      setLiveMsg(isZh ? "复制失败，请手动复制" : "Copy failed");
    }
  };

  const isZh = locale === "zh";
  const badgeQuery = badgeMetric === "status" ? "" : `?metric=${badgeMetric}`;
  const badgeUrl = `https://status.ljhboard.cn/badge/${meta.slug}.svg${badgeQuery}`;
  const pageUrl = `https://status.ljhboard.cn/status/${meta.slug}/`;
  const badgeMarkdown = `[![${meta.name} Status](${badgeUrl})](${pageUrl})`;
  const badgeHtml = `<a href="${pageUrl}"><img src="${badgeUrl}" alt="${meta.name} Status" /></a>`;
  const integrationSnippets: Record<"json" | "feishu" | "wecom" | "discord", string> = {
    json: `curl -fsSL "https://status.ljhboard.cn/api/v1/services/${meta.slug}" | jq '.service | {status: .overall_status, uptime_30d, probe_jitter}'`,
    feishu: `# Cron / CI 轮询：异常时推送飞书机器人 Webhook（免登录）\nSTATUS=$(curl -fsSL "https://status.ljhboard.cn/api/v1/services/${meta.slug}" | jq -r '.service.overall_status')\nif [ "$STATUS" != "operational" ]; then\n  curl -X POST "$FEISHU_WEBHOOK_URL" -H "Content-Type: application/json" \\\n    -d "{\\"msg_type\\":\\"text\\",\\"content\\":{\\"text\\":\\"[StatusTape] ${meta.name} 状态异常：$STATUS\\n详情：${pageUrl}\\"}}"\nfi`,
    wecom: `# Cron / CI 轮询：异常时推送企业微信群机器人（免登录）\nSTATUS=$(curl -fsSL "https://status.ljhboard.cn/api/v1/services/${meta.slug}" | jq -r '.service.overall_status')\nif [ "$STATUS" != "operational" ]; then\n  curl -X POST "$WECOM_WEBHOOK_URL" -H "Content-Type: application/json" \\\n    -d "{\\"msgtype\\":\\"markdown\\",\\"markdown\\":{\\"content\\":\\"**[StatusTape] ${meta.name} 状态异常**：$STATUS\\n> [查看时间线](${pageUrl})\\"}}"\nfi`,
    discord: `# Cron / n8n / GitHub Actions：异常时推送 Discord Webhook\nSTATUS=$(curl -fsSL "https://status.ljhboard.cn/api/v1/services/${meta.slug}" | jq -r '.service.overall_status')\nif [ "$STATUS" != "operational" ]; then\n  curl -X POST "$DISCORD_WEBHOOK_URL" -H "Content-Type: application/json" \\\n    -d "{\\"content\\":\\"[StatusTape] **${meta.name}** status: \`$STATUS\` — ${pageUrl}\\"}"\nfi`,
  };

  const isAI = meta.category === "ai";

  return (
    <div>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 10, marginBottom: 14 }}>
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 10 }}>
          <StatusBadge status={detail.service.overall_status} locale={locale} />
          {detail.service.probe_jitter && (
            <span
              title={isZh ? "直连探测最近触发了重试或中转兜底，不代表官方已确认故障" : "Direct probe recently retried or fell back to relay; not an officially confirmed outage"}
              style={{
                padding: "2px 8px",
                borderRadius: 999,
                fontSize: 12,
                fontWeight: 600,
                background: "rgba(217, 119, 6, 0.14)",
                color: "#d97706",
                border: "1px solid rgba(217, 119, 6, 0.35)",
              }}
            >
              {isZh ? "边缘探测出现波动（非官方确认故障）" : "Edge probe jitter (unconfirmed)"}
            </span>
          )}
          <span style={{ fontSize: 13, color: "var(--text-muted)" }}>{detail.service.status_description}</span>
        </div>
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 8 }}>
          <a
            className="st-btn"
            href={feedHref("rss", locale, `service=${meta.slug}`)}
            data-umami-event="copy_feed"
          >
            <Rss size={13} />
            <span>RSS</span>
          </a>
          <a
            className="st-btn"
            href={getOfficialFeedUrl(meta.slug)}
            target="_blank"
            rel="noopener noreferrer"
            data-umami-event="outbound_official"
            data-umami-event-service={meta.slug}
          >
            <Rss size={13} />
            <span>RSS ({t.detail.officialPage})</span>
            <ExternalLink size={12} />
          </a>
          <a
            className="st-btn"
            href={meta.officialUrl}
            target="_blank"
            rel="noopener noreferrer"
            data-umami-event="outbound_official"
            data-umami-event-service={meta.slug}
          >
            <span>{t.detail.officialPage}</span>
            <ExternalLink size={13} />
          </a>
        </div>
      </div>

      <div className="st-kpi-grid">
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.uptime30d}</div>
          <div className="st-kpi-val">{detail.service.uptime_30d.toFixed(2)}%</div>
        </div>
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.uptime90d}</div>
          <div className="st-kpi-val">{detail.service.uptime_90d.toFixed(2)}%</div>
        </div>
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.incidents90d}</div>
          <div className="st-kpi-val">{detail.service.incidents_90d}</div>
        </div>
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.mttr90d}</div>
          <div className="st-kpi-val">
            {detail.service.mttr_minutes_90d > 0 ? formatDuration(detail.service.mttr_minutes_90d) : "—"}
          </div>
        </div>
      </div>

      <section className="st-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 8, marginBottom: 10 }}>
          <h2 className="st-section-title" style={{ margin: 0 }}>{t.detail.heatmapTitle}</h2>
          <span style={{ fontSize: 12, color: "var(--text-dim)" }}>{t.detail.heatmapSub}</span>
        </div>
        <UptimeHeatmap days={daily90} />
      </section>

      <section className="st-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, marginBottom: 10 }}>
          <h2 className="st-section-title" style={{ margin: 0 }}>
            {t.detail.componentsTitle} ({components.length})
          </h2>
          {canCollapse && (
            <button
              type="button"
              className="st-btn"
              onClick={() => setShowAllComponents((v) => !v)}
            >
              {showAllComponents ? t.detail.hideOperationalComponents : `${t.detail.showAllComponents} (${components.length})`}
            </button>
          )}
        </div>
        {visibleComponents.length === 0 ? (
          <p style={{ margin: 0, fontSize: 13, color: "var(--text-muted)" }}>{t.detail.noComponents}</p>
        ) : (
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(240px, 1fr))", gap: 8 }}>
            {visibleComponents.map((c) => (
              <div
                key={c.component_key}
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: 8,
                  padding: "8px 10px",
                  border: "1px solid var(--border)",
                  borderRadius: "var(--radius-sm)",
                  fontSize: 12.5,
                }}
              >
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{c.name}</span>
                <StatusBadge status={c.status} locale={locale} />
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="st-card">
        <h2 className="st-section-title">{t.detail.incidentsTitle}</h2>
        {incidents.length === 0 ? (
          <p style={{ margin: 0, fontSize: 13, color: "var(--text-muted)" }}>{t.detail.noArchivedIncidents}</p>
        ) : (
          incidents.map((inc) => (
            <div key={inc.id} className="st-incident-item">
              <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                <a
                  href={localizePath(inc.is_indexable ? `/incident/${meta.slug}/${inc.id}/` : `/incident/?id=${inc.id}`, locale)}
                  style={{ fontWeight: 600 }}
                >
                  {inc.title}
                </a>
                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <ImpactBadge impact={inc.impact} locale={locale} />
                  <span className="mono" style={{ fontSize: 12, color: "var(--text-dim)" }}>
                    {inc.started_at.slice(0, 10)} · {formatDuration(inc.duration_minutes)}
                  </span>
                </div>
              </div>
              {inc.summary && (
                <p style={{ margin: "4px 0 0", fontSize: 12.5, color: "var(--text-muted)" }}>{inc.summary}</p>
              )}
            </div>
          ))
        )}
      </section>

      <section className="st-card">
        <span className="sr-only" role="status" aria-live="polite">{liveMsg}</span>
        <h2 className="st-section-title">{isZh ? "实时状态徽章与免登录接入" : "Live SVG Badges & Zero-Login Integrations"}</h2>
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 10, marginBottom: 10 }}>
          <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
            <img src={`/badge/${meta.slug}.svg${badgeQuery}`} alt={`${meta.name} status badge`} width={140} height={20} style={{ width: "auto", height: 20 }} />
            {(["status", "uptime30d", "uptime90d"] as const).map((m) => (
              <button
                key={m}
                type="button"
                className="st-btn"
                aria-pressed={badgeMetric === m}
                style={badgeMetric === m ? { borderColor: "var(--accent)", fontWeight: 600 } : undefined}
                onClick={() => setBadgeMetric(m)}
              >
                {m === "status" ? (isZh ? "实时状态" : "Status") : m === "uptime30d" ? "30d SLA" : "90d SLA"}
              </button>
            ))}
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
            <button type="button" className="st-btn" onClick={() => copyText("md", badgeMarkdown)}>
              {copiedKey === "md" ? <Check size={13} aria-hidden="true" /> : <Copy size={13} aria-hidden="true" />}
              <span>{copiedKey === "md" ? t.detail.copiedBtn : "Markdown"}</span>
            </button>
            <button type="button" className="st-btn" onClick={() => copyText("html", badgeHtml)}>
              {copiedKey === "html" ? <Check size={13} aria-hidden="true" /> : <Copy size={13} aria-hidden="true" />}
              <span>{copiedKey === "html" ? t.detail.copiedBtn : "HTML"}</span>
            </button>
            <button type="button" className="st-btn" onClick={() => copyText("svg", badgeUrl)}>
              {copiedKey === "svg" ? <Check size={13} aria-hidden="true" /> : <Copy size={13} aria-hidden="true" />}
              <span>{copiedKey === "svg" ? t.detail.copiedBtn : "SVG URL"}</span>
            </button>
          </div>
        </div>
        <div role="tablist" aria-label={isZh ? "接入方式" : "Integration format"} style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 8 }}>
          {(
            [
              ["feishu", isZh ? "飞书 Webhook" : "Feishu"],
              ["wecom", isZh ? "企业微信" : "WeCom"],
              ["discord", "Discord"],
              ["json", "JSON API"],
            ] as const
          ).map(([key, label], idx, list) => (
            <button
              key={key}
              ref={(el) => {
                integTabRefs.current[key] = el;
              }}
              type="button"
              role="tab"
              aria-selected={integTab === key}
              tabIndex={integTab === key ? 0 : -1}
              className="st-btn"
              style={integTab === key ? { borderColor: "var(--accent)", fontWeight: 600 } : undefined}
              onClick={() => setIntegTab(key)}
              onKeyDown={(e) => {
                let nextIdx = -1;
                if (e.key === "ArrowRight") nextIdx = (idx + 1) % list.length;
                else if (e.key === "ArrowLeft") nextIdx = (idx - 1 + list.length) % list.length;
                else if (e.key === "Home") nextIdx = 0;
                else if (e.key === "End") nextIdx = list.length - 1;
                if (nextIdx >= 0) {
                  e.preventDefault();
                  const nextKey = list[nextIdx][0];
                  setIntegTab(nextKey);
                  integTabRefs.current[nextKey]?.focus();
                }
              }}
            >
              {label}
            </button>
          ))}
        </div>
        <div className="st-code-box" style={{ alignItems: "flex-start" }}>
          <pre style={{ margin: 0, whiteSpace: "pre-wrap", wordBreak: "break-all", fontSize: 12, flex: 1 }}>
            <code>{integrationSnippets[integTab]}</code>
          </pre>
          <button
            type="button"
            className="st-btn"
            onClick={() => copyText("integ", integrationSnippets[integTab])}
          >
            {copiedKey === "integ" ? <Check size={13} aria-hidden="true" /> : <Copy size={13} aria-hidden="true" />}
            <span>{copiedKey === "integ" ? t.detail.copiedBtn : t.detail.copyBtn}</span>
          </button>
        </div>
      </section>

      <section className="st-card">
        <h2 className="st-section-title">{t.detail.troubleshootTitle}</h2>
        <p style={{ margin: "0 0 8px", fontSize: 12.5, color: "var(--text-muted)" }}>
          {t.detail.quickCheckCmd} · <code>{meta.errorCodes}</code>
        </p>
        <div className="st-code-box">
          <code>{meta.checkCmd}</code>
          <button
            type="button"
            className="st-btn"
            onClick={copyCmd}
            data-umami-event="copy_troubleshoot_cmd"
          >
            {copied ? <Check size={13} /> : <Copy size={13} />}
            <span>{copied ? t.detail.copiedBtn : t.detail.copyBtn}</span>
          </button>
        </div>
      </section>

      <section className="st-card">
        <h2 className="st-section-title">{t.detail.ecosystemTitle}</h2>
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 10 }}>
          <span style={{ fontSize: 13, color: "var(--text-muted)" }}>
            {isAI ? t.detail.ecosystemAiDesc : t.detail.ecosystemCloudDesc}
          </span>
          <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 8 }}>
            <a
              className="st-btn"
              href={isAI ? "https://free.ljhboard.cn/ai-models/" : "https://free.ljhboard.cn/"}
              target="_blank"
              rel="noopener noreferrer"
              data-umami-event="crosslink_click"
              data-umami-event-target="free"
              data-umami-event-service={meta.slug}
            >
              <span>FreeTape</span>
              <ExternalLink size={13} />
            </a>
            <a
              className="st-btn"
              href={isAI ? "https://price.ljhboard.cn" : "https://cloud.ljhboard.cn"}
              target="_blank"
              rel="noopener noreferrer"
              data-umami-event="crosslink_click"
              data-umami-event-target={isAI ? "price" : "cloud"}
              data-umami-event-service={meta.slug}
            >
              <span>{isAI ? t.detail.visitPriceTape : t.detail.visitCloudTape}</span>
              <ExternalLink size={13} />
            </a>
          </div>
        </div>
      </section>
    </div>
  );
}
