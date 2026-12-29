import type { ServiceCategory } from "@/i18n/dict";
import type { ServiceSlug, SupportedLocale } from "@/i18n/locales";

export interface ServiceMeta {
  slug: ServiceSlug;
  name: string;
  category: ServiceCategory;
  officialUrl: string;
  abbr: string;
  color: string;
  checkCmd: string;
  errorCodes: string;
}

export const SERVICE_META: Record<ServiceSlug, ServiceMeta> = {
  openai: {
    slug: "openai",
    name: "OpenAI",
    category: "ai",
    officialUrl: "https://status.openai.com/",
    abbr: "OA",
    color: "#10a37f",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.openai.com/v1/models",
    errorCodes: "429 (quota/rate limit) vs 502/503 (upstream overload)",
  },
  anthropic: {
    slug: "anthropic",
    name: "Anthropic (Claude)",
    category: "ai",
    officialUrl: "https://status.claude.com/",
    abbr: "CL",
    color: "#d97757",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.anthropic.com/v1/messages",
    errorCodes: "529 (Overloaded) vs 429 (Rate limit) vs 500 (API error)",
  },
  "gcp-gemini": {
    slug: "gcp-gemini",
    name: "Google Cloud & Gemini",
    category: "ai",
    officialUrl: "https://status.cloud.google.com/",
    abbr: "GM",
    color: "#4285f4",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://generativelanguage.googleapis.com/v1beta/models",
    errorCodes: "429 (RESOURCE_EXHAUSTED) vs 503 (UNAVAILABLE)",
  },
  cursor: {
    slug: "cursor",
    name: "Cursor",
    category: "ai",
    officialUrl: "https://status.cursor.com/",
    abbr: "CR",
    color: "#18181b",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api2.cursor.sh/",
    errorCodes: "429 (fast-request limit) vs 502/503 (proxy/model outage)",
  },
  xai: {
    slug: "xai",
    name: "xAI (Grok)",
    category: "ai",
    officialUrl: "https://status.x.ai/",
    abbr: "XA",
    color: "#27272a",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.x.ai/v1/models",
    errorCodes: "429 (rate limit) vs 503 (inference cluster degraded)",
  },
  perplexity: {
    slug: "perplexity",
    name: "Perplexity",
    category: "ai",
    officialUrl: "https://status.perplexity.com/",
    abbr: "PX",
    color: "#1fb8cd",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.perplexity.ai/chat/completions",
    errorCodes: "429 (tier limit) vs 502/504 (search pipeline timeout)",
  },
  groq: {
    slug: "groq",
    name: "Groq",
    category: "ai",
    officialUrl: "https://groqstatus.com/",
    abbr: "GQ",
    color: "#f55036",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.groq.com/openai/v1/models",
    errorCodes: "429 (TPM/RPM cap) vs 503 (LPU capacity unavailable)",
  },
  github: {
    slug: "github",
    name: "GitHub",
    category: "dev",
    officialUrl: "https://www.githubstatus.com/",
    abbr: "GH",
    color: "#24292f",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.github.com/zen",
    errorCodes: "403/429 (API rate limit) vs 500/502/503 (Git/Actions outage)",
  },
  cloudflare: {
    slug: "cloudflare",
    name: "Cloudflare",
    category: "dev",
    officialUrl: "https://www.cloudflarestatus.com/",
    abbr: "CF",
    color: "#f38020",
    checkCmd: "curl -sS https://1.1.1.1/cdn-cgi/trace | head -n 6",
    errorCodes: "520-526 (origin error) vs 500/502 (edge/Workers incident)",
  },
  vercel: {
    slug: "vercel",
    name: "Vercel",
    category: "dev",
    officialUrl: "https://www.vercel-status.com/",
    abbr: "VC",
    color: "#111111",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.vercel.com/",
    errorCodes: "502/504 (FUNCTION_INVOCATION_TIMEOUT) vs edge routing degradation",
  },
  npm: {
    slug: "npm",
    name: "npm",
    category: "dev",
    officialUrl: "https://status.npmjs.org/",
    abbr: "NP",
    color: "#cb3837",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://registry.npmjs.org/-/ping",
    errorCodes: "E429 (rate limit) vs E500/E503 (registry/CDN disruption)",
  },
  sentry: {
    slug: "sentry",
    name: "Sentry",
    category: "dev",
    officialUrl: "https://status.sentry.io/",
    abbr: "ST",
    color: "#362d59",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://sentry.io/api/0/",
    errorCodes: "429 (ingestion quota) vs 502/503 (relay/ingest delay)",
  },
  supabase: {
    slug: "supabase",
    name: "Supabase",
    category: "dev",
    officialUrl: "https://status.supabase.com/",
    abbr: "SB",
    color: "#3ecf8e",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.supabase.com/",
    errorCodes: "540/503 (connection pool exhausted vs regional outage)",
  },
  render: {
    slug: "render",
    name: "Render",
    category: "dev",
    officialUrl: "https://status.render.com/",
    abbr: "RN",
    color: "#46e3b7",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.render.com/v1/services",
    errorCodes: "502/503 (cold start/crash vs Render regional outage)",
  },
  flyio: {
    slug: "flyio",
    name: "Fly.io",
    category: "dev",
    officialUrl: "https://status.flyio.net/",
    abbr: "FL",
    color: "#7c3aed",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.machines.dev/",
    errorCodes: "502 (app crash) vs regional Anycast / Machines API incident",
  },
  upstash: {
    slug: "upstash",
    name: "Upstash",
    category: "dev",
    officialUrl: "https://status.upstash.com/",
    abbr: "UP",
    color: "#00e9a3",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.upstash.com/",
    errorCodes: "429 (daily command cap) vs regional Redis/Kafka degradation",
  },
  linear: {
    slug: "linear",
    name: "Linear",
    category: "dev",
    officialUrl: "https://linearstatus.com/",
    abbr: "LN",
    color: "#5e6ad2",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.linear.app/graphql",
    errorCodes: "429 (GraphQL complexity limit) vs 502/503 (sync outage)",
  },
  jira: {
    slug: "jira",
    name: "Atlassian Jira",
    category: "dev",
    officialUrl: "https://jira-software.status.atlassian.com/",
    abbr: "JR",
    color: "#0052cc",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://jira-software.status.atlassian.com/api/v2/status.json",
    errorCodes: "429 (REST rate limit) vs 503 (Atlassian tenant disruption)",
  },
  bitbucket: {
    slug: "bitbucket",
    name: "Atlassian Bitbucket",
    category: "dev",
    officialUrl: "https://bitbucket.status.atlassian.com/",
    abbr: "BB",
    color: "#2684ff",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.bitbucket.org/2.0/repositories",
    errorCodes: "502/503 (Git SSH/HTTPS or Pipelines disruption)",
  },
  aws: {
    slug: "aws",
    name: "Amazon Web Services",
    category: "cloud",
    officialUrl: "https://health.aws.amazon.com/health/status",
    abbr: "AW",
    color: "#ff9900",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://ec2.us-east-1.amazonaws.com/",
    errorCodes: "503 SlowDown (S3/Bedrock throttle) vs regional AWS Health event",
  },
  digitalocean: {
    slug: "digitalocean",
    name: "DigitalOcean",
    category: "cloud",
    officialUrl: "https://status.digitalocean.com/",
    abbr: "DO",
    color: "#0080ff",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.digitalocean.com/v2/",
    errorCodes: "429 (API token limit) vs regional Droplet/Spaces incident",
  },
  stripe: {
    slug: "stripe",
    name: "Stripe",
    category: "collab",
    officialUrl: "https://www.stripestatus.com/",
    abbr: "SP",
    color: "#635bff",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.stripe.com/v1/charges",
    errorCodes: "429 (rate limit) vs 500/502/503 (API or Webhook delay)",
  },
  twilio: {
    slug: "twilio",
    name: "Twilio",
    category: "collab",
    officialUrl: "https://status.twilio.com/",
    abbr: "TW",
    color: "#f22f46",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.twilio.com/",
    errorCodes: "20429 (concurrency limit) vs carrier/SMS regional outage",
  },
  figma: {
    slug: "figma",
    name: "Figma",
    category: "collab",
    officialUrl: "https://status.figma.com/",
    abbr: "FG",
    color: "#a259ff",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://api.figma.com/v1/me",
    errorCodes: "429 (REST limit) vs multiplayer/file sync outage",
  },
  discord: {
    slug: "discord",
    name: "Discord",
    category: "collab",
    officialUrl: "https://discordstatus.com/",
    abbr: "DC",
    color: "#5865f2",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://discord.com/api/v10/gateway",
    errorCodes: "429 (Cloudflare/bot rate limit) vs Gateway/Voice outage",
  },
  reddit: {
    slug: "reddit",
    name: "Reddit",
    category: "collab",
    officialUrl: "https://www.redditstatus.com/",
    abbr: "RD",
    color: "#ff4500",
    checkCmd: "curl -sS -o /dev/null -w '%{http_code} %{time_total}s\\n' https://www.reddit.com/robots.txt",
    errorCodes: "429 (OAuth/IP limit) vs 500/503 (CDN/API incident)",
  },
};

export function getOfficialFeedUrl(slug: ServiceSlug): string {
  switch (slug) {
    case "xai":
    case "cursor":
      return "https://status.x.ai/feed.xml";
    case "gcp-gemini":
      return "https://status.cloud.google.com/en/feed.atom";
    case "aws":
      return "https://status.aws.amazon.com/rss/all.rss";
    default:
      return `${SERVICE_META[slug].officialUrl.replace(/\/+$/, "")}/history.rss`;
  }
}

export function buildServiceSeo(slug: ServiceSlug, locale: SupportedLocale) {
  const m = SERVICE_META[slug];
  switch (locale) {
    case "zh":
      return {
        title: `${m.name} 实时状态与故障监控 — 今天挂了吗？90天SLA与排查 | StatusTape`,
        h1: `${m.name} 实时状态与永久故障档案`,
        desc: `实时查询 ${m.name} 官方状态、子组件故障、90天可用率热力图与 MTTR 恢复时长，区分 ${m.errorCodes} 与本地网络问题。`,
        faqQ1: `${m.name} 现在挂了吗？如何确认是官方故障还是本地网络问题？`,
        faqA1: `上方状态灯每 3–10 分钟直接同步 ${m.name} 官方状态页（${m.officialUrl}）。若官方显示「正常运行」但本机报错，建议先执行本页提供的 curl 自检命令排查代理、DNS 或防火墙问题。`,
        faqQ2: `遇到 ${m.errorCodes} 该怎么区分？`,
        faqA2: `429 通常属于账号额度、并发或频率限制，不会触发官方全站故障；502/503/529 若伴随上方活跃事故，则为上游官方服务过载或中断，建议退避重试或暂时切换备用渠道。`,
      };
    case "ru":
      return {
        title: `Статус ${m.name} сейчас — не работает ли ${m.name}? Архив сбоев и SLA | StatusTape`,
        h1: `Статус ${m.name} в реальном времени и архив сбоев`,
        desc: `Проверьте официальный статус ${m.name}, состояние компонентов, аптайм за 90 дней, MTTR и диагностику ошибок (${m.errorCodes}).`,
        faqQ1: `Не работает ${m.name} прямо сейчас? Как отличить глобальный сбой от проблемы сети?`,
        faqA1: `Индикатор выше синхронизируется с официальной страницей ${m.name} (${m.officialUrl}) каждые 3–10 минут. Если статус «Работает», проверьте прокси, DNS или выполните команду curl на этой странице.`,
        faqQ2: `В чём разница между ${m.errorCodes}?`,
        faqA2: `Код 429 обычно означает лимит квоты или частоты запросов, а 502/503/529 при наличии активного инцидента указывает на перегрузку или сбой со стороны провайдера.`,
      };
    case "ja":
      return {
        title: `${m.name} 障害・稼働状況リアルタイム監視 — 90日SLA＆復旧時間 | StatusTape`,
        h1: `${m.name} リアルタイム稼働状況と永久障害アーカイブ`,
        desc: `${m.name} の公式ステータス、コンポーネント状態、90日稼働率、MTTR、および ${m.errorCodes} の切り分けガイド。`,
        faqQ1: `${m.name} は現在障害が発生していますか？`,
        faqA1: `ページ上部のステータスは ${m.name} 公式ページ（${m.officialUrl}）から3〜10分ごとに自動取得しています。正常表示の場合はcurlコマンドでローカル回線やプロキシをご確認ください。`,
        faqQ2: `${m.errorCodes} の違いは何ですか？`,
        faqA2: `429は主に利用枠やレート制限です。502/503/529が公式障害と同時に発生している場合は上流の過負荷・障害のため、指数バックオフまたは代替経路をお試しください。`,
      };
    case "ko":
      return {
        title: `${m.name} 실시간 장애 및 상태 확인 — 90일 가동률·MTTR | StatusTape`,
        h1: `${m.name} 실시간 상태 및 영구 장애 아카이브`,
        desc: `${m.name} 공식 상태, 구성 요소 점검, 90일 가동률 히트맵, MTTR 및 ${m.errorCodes} 진단 가이드.`,
        faqQ1: `${m.name} 지금 장애인가요? 공식 장애와 로컬 네트워크 오류는 어떻게 구분하나요?`,
        faqA1: `상단 상태는 ${m.name} 공식 상태 페이지(${m.officialUrl})와 3~10분마다 동기화됩니다. 정상으로 표시된다면 본 페이지의 curl 명령으로 프록시·DNS를 점검하세요.`,
        faqQ2: `${m.errorCodes} 오류는 어떻게 구분하나요?`,
        faqA2: `429는 계정 한도나 요청 제한인 경우가 많고, 502/503/529는 공식 장애가 함께 표시될 때 업스트림 과부하 또는 장애를 의미합니다.`,
      };
    case "es":
      return {
        title: `¿Está caído ${m.name}? Estado en vivo, SLA 90 días y diagnóstico | StatusTape`,
        h1: `Estado en vivo de ${m.name} y archivo de incidentes`,
        desc: `Consulta el estado oficial de ${m.name}, componentes, disponibilidad de 90 días, MTTR y guía para ${m.errorCodes}.`,
        faqQ1: `¿Está caído ${m.name} ahora mismo?`,
        faqA1: `El indicador superior consulta la página oficial de ${m.name} (${m.officialUrl}) cada 3–10 minutos. Si figura operativo, ejecuta el comando curl para comprobar DNS o proxy local.`,
        faqQ2: `¿Cómo diferenciar ${m.errorCodes}?`,
        faqA2: `Un 429 suele indicar límite de cuota o tasa; un 502/503/529 acompañado de un incidente activo confirma sobrecarga o caída oficial.`,
      };
    case "de":
      return {
        title: `${m.name} Störung? Live-Status, 90-Tage-SLA & Diagnose | StatusTape`,
        h1: `${m.name} Live-Status & Permanentes Vorfallarchiv`,
        desc: `Offizieller Live-Status von ${m.name}, Komponenten, 90-Tage-Uptime, MTTR und Diagnosehilfe für ${m.errorCodes}.`,
        faqQ1: `Hat ${m.name} gerade eine Störung?`,
        faqA1: `Der Status oben wird alle 3–10 Minuten von der offiziellen Seite (${m.officialUrl}) aktualisiert. Zeigt er „Betriebsbereit“, prüfe bitte Proxy/DNS mit dem curl-Befehl.`,
        faqQ2: `Wie unterscheide ich ${m.errorCodes}?`,
        faqA2: `429 deutet meist auf Kontingent- oder Rate-Limits hin; 502/503/529 bei aktivem Vorfall weist auf eine offizielle Überlastung oder Störung hin.`,
      };
    default:
      return {
        title: `Is ${m.name} Down? Live Status, 90-Day SLA & Outage Archive | StatusTape`,
        h1: `${m.name} Live Status & Permanent Incident Archive`,
        desc: `Check live ${m.name} official status, component health, 90-day uptime heatmap, median MTTR, and troubleshoot ${m.errorCodes}.`,
        faqQ1: `Is ${m.name} down right now or is it my local network?`,
        faqA1: `StatusTape polls ${m.name}'s official status page (${m.officialUrl}) every 3–10 minutes. If it shows Operational, run the curl check below to rule out local DNS, firewall, or proxy issues.`,
        faqQ2: `How do I distinguish ${m.errorCodes}?`,
        faqA2: `HTTP 429 generally indicates account quota or rate limits rather than a global outage; HTTP 502/503/529 alongside an active incident confirms upstream overload or disruption.`,
      };
  }
}
