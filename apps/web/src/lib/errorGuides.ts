import type { ServiceSlug, SupportedLocale } from "@/i18n/locales";

export type ErrorGuideSlug =
  | "claude-529-overloaded"
  | "openai-429-rate-limit"
  | "cloudflare-520-522-524";

export const ALL_ERROR_GUIDE_SLUGS: readonly ErrorGuideSlug[] = [
  "claude-529-overloaded",
  "openai-429-rate-limit",
  "cloudflare-520-522-524",
] as const;

export interface ErrorCompareRow {
  code: string;
  scope: string;
  billingImpact: string;
  action: string;
}

export interface ErrorGuideCopy {
  title: string;
  h1: string;
  description: string;
  directAnswer: string;
  faqQ1: string;
  faqA1: string;
  faqQ2: string;
  faqA2: string;
}

export interface ErrorGuideDef {
  slug: ErrorGuideSlug;
  serviceSlug: ServiceSlug;
  serviceName: string;
  curlCommand: string;
  fallbackSnippet: string;
  rows: ErrorCompareRow[];
  copy: Record<SupportedLocale, ErrorGuideCopy>;
}

export const ERROR_GUIDES: Record<ErrorGuideSlug, ErrorGuideDef> = {
  "claude-529-overloaded": {
    slug: "claude-529-overloaded",
    serviceSlug: "anthropic",
    serviceName: "Anthropic (Claude)",
    curlCommand: `curl -sS -w "\\nHTTP:%{http_code} Time:%{time_total}s\\n" https://status.anthropic.com/api/v2/status.json`,
    fallbackSnippet: `# Exponential backoff + fallback model in Claude Code\nclaude --fallback-model claude-sonnet-4-5\n# Inside an active session:\n/model claude-sonnet-4-5`,
    rows: [
      {
        code: "HTTP 529 (overloaded_error)",
        scope: "Anthropic global server capacity spike",
        billingImpact: "Does NOT count against your personal rate limit or quota",
        action: "Retry with exponential backoff + jitter (2s/4s/8s) or switch to fallback model",
      },
      {
        code: "HTTP 429 (rate_limit_error)",
        scope: "Your workspace RPM / ITPM / OTPM or spend cap",
        billingImpact: "Personal account/workspace quota reached",
        action: "Honor Retry-After header, lower concurrency, or upgrade tier",
      },
      {
        code: "HTTP 500 / 503 (api_error)",
        scope: "Anthropic internal backend fault",
        billingImpact: "Not billed for failed non-streaming calls",
        action: "Check StatusTape live status and failover to OpenRouter / Gemini",
      },
    ],
    copy: {
      en: {
        title: "Claude 529 Overloaded Error: Fix, 529 vs 429 & Live Status — StatusTape",
        h1: "Claude 529 Overloaded Error: Root Cause, 529 vs 429 & Instant Fix",
        description:
          "Getting HTTP 529 overloaded_error in Claude API or Claude Code? Learn the difference between 529 and 429, check live Anthropic outage status, and apply curl + fallback fixes.",
        directAnswer:
          "HTTP 529 (overloaded_error) in Claude API and Claude Code means Anthropic's servers are temporarily saturated globally—not that you hit your account rate limit (HTTP 429). Failed 529 calls do not consume your personal quota; fix them with exponential backoff, Claude Code --fallback-model, or switching to a backup provider while checking StatusTape live status below.",
        faqQ1: "What is the difference between Claude HTTP 529 and HTTP 429?",
        faqA1:
          "HTTP 529 (overloaded_error) is a global Anthropic capacity issue that does not count against your personal rate limit. HTTP 429 (rate_limit_error) means your own API key or workspace exceeded RPM/TPM or monthly spend limits.",
        faqQ2: "How do I fix repeated 529 errors in Claude Code?",
        faqA2:
          "Use exponential backoff with jitter for API calls, start Claude Code with --fallback-model (or run /model inside a session) to switch away from an overloaded model, and verify global Anthropic status on StatusTape.",
      },
      zh: {
        title: "Claude 529 Overloaded 报错排查与 429 区别（含实时状态与修复） — StatusTape",
        h1: "Claude 529 Overloaded 报错：根因、529 与 429 区别及快速修复",
        description:
          "Claude API 或 Claude Code 频繁返回 HTTP 529 overloaded_error？一文区分 529 全局过载与 429 个人限流，附 curl 检测命令、备用模型切换与 Anthropic 实时状态。",
        directAnswer:
          "Claude API 与 Claude Code 返回 HTTP 529（overloaded_error）代表 Anthropic 官方服务端全局算力过载，与个人账号触发速率/月限额的 HTTP 429（rate_limit_error）完全不同，且 529 报错不扣个人配额。建议立即在下方核对实时状态，启用指数退避重试或在 Claude Code 使用 --fallback-model 切换备用模型。",
        faqQ1: "Claude 529 和 429 报错有什么本质区别？",
        faqA1:
          "HTTP 529（overloaded_error）是 Anthropic 服务端全局容量过载，不计入个人限流配额；HTTP 429（rate_limit_error）是你的 API Key 或账号触及每分钟请求/Token 上限或支出限额。",
        faqQ2: "Claude Code 一直报 Repeated 529 怎么处理？",
        faqA2:
          "先用下方 curl 确认是否为官方全局波动；在 Claude Code 启动时加 --fallback-model 参数或会话内输入 /model 切到 Sonnet 备用，高并发服务可临时切流至 FreeTape 免费模型或 CloudTape 多模型路由。",
      },
      ru: {
        title: "Claude ошибка 529 Overloaded: что делать, отличие 529 от 429 и статус — StatusTape",
        h1: "Ошибка 529 Overloaded в Claude API и Claude Code: причины и исправление",
        description:
          "Почему в Claude Code появляется ошибка 529 Overloaded? Разница между 529 и 429, проверка живого статуса Anthropic через curl и настройка fallback-модели.",
        directAnswer:
          "Ошибка HTTP 529 (overloaded_error) в Claude API и Claude Code означает временную перегрузку серверов Anthropic, а не превышение вашего личного лимита (HTTP 429). Запросы с 529 не списывают вашу квоту — используйте экспоненциальный backoff, флаг --fallback-model или проверьте живой статус ниже.",
        faqQ1: "Чем ошибка 529 отличается от 429 в Claude API?",
        faqA1:
          "529 (overloaded_error) — это глобальная перегрузка на стороне Anthropic, не влияющая на ваш лимит. 429 (rate_limit_error) означает превышение личных лимитов RPM/TPM или бюджета аккаунта.",
        faqQ2: "Как быстро обойти 529 Overloaded в Claude Code?",
        faqA2:
          "Запустите Claude Code с флагом --fallback-model или переключите модель командой /model, а при затяжном сбое временно переключитесь на резервные API.",
      },
      ja: {
        title: "Claude 529 Overloaded エラー対処法：429 との違いとリアルタイム障害状況 — StatusTape",
        h1: "Claude 529 Overloaded エラーの原因・429との違い・即効対処法",
        description:
          "Claude API / Claude Code の HTTP 529 overloaded_error と 429 rate_limit_error の違い、curl 診断コマンド、フォールバック設定を解説。",
        directAnswer:
          "HTTP 529（overloaded_error）は Anthropic 側の全体的な高負荷を意味し、個人枠超過の 429（rate_limit_error）とは異なります。529 は個人クォータを消費しないため、指数バックオフまたは --fallback-model で回避してください。",
        faqQ1: "Claude の 529 と 429 の違いは？",
        faqA1: "529 はサーバー側の容量逼迫（個人枠非消費）、429 は自分のアカウントの RPM/TPM 上限超過です。",
        faqQ2: "Claude Code で 529 が続く時の対処法は？",
        faqA2: "--fallback-model または /model で別モデルへ切替え、StatusTape で公式障害状況を確認してください。",
      },
      ko: {
        title: "Claude 529 Overloaded 오류 해결: 529 vs 429 차이 및 실시간 상태 — StatusTape",
        h1: "Claude 529 Overloaded 오류 원인, 429와의 차이 및 즉시 해결법",
        description:
          "Claude API 및 Claude Code의 HTTP 529 overloaded_error와 429 오류 차이, curl 진단 및 fallback 모델 설정 가이드.",
        directAnswer:
          "HTTP 529(overloaded_error)는 Anthropic 서버의 전역 과부하로 개인 한도 초과(429)가 아닙니다. 개인 할당량에 차감되지 않으며 지수 백오프나 --fallback-model로 대응하세요.",
        faqQ1: "Claude 529와 429 오류의 차이는 무엇인가요?",
        faqA1: "529는 서버 전역 과부하(할당량 미차감), 429는 본인 계정의 RPM/TPM 한도 초과입니다.",
        faqQ2: "Claude Code에서 529가 반복되면 어떻게 하나요?",
        faqA2: "--fallback-model 플래그나 /model 명령으로 대체 모델로 전환하고 아래 실시간 상태를 확인하세요.",
      },
      es: {
        title: "Error Claude 529 Overloaded: solución, 529 vs 429 y estado en vivo — StatusTape",
        h1: "Error Claude 529 Overloaded: causa raíz, 529 vs 429 y cómo solucionarlo",
        description:
          "Diferencia entre HTTP 529 overloaded_error y 429 rate_limit_error en Claude API y Claude Code, prueba curl y estado en tiempo real.",
        directAnswer:
          "HTTP 529 (overloaded_error) indica saturación global en los servidores de Anthropic, no un límite personal (429). No consume tu cuota; aplica backoff exponencial o --fallback-model.",
        faqQ1: "¿Cuál es la diferencia entre 529 y 429 en Claude?",
        faqA1: "529 es sobrecarga global del servidor sin consumo de cuota; 429 es exceso de tu límite RPM/TPM.",
        faqQ2: "¿Cómo mitigar 529 en Claude Code?",
        faqA2: "Usa --fallback-model o /model para cambiar de modelo y verifica el estado en vivo de Anthropic.",
      },
      de: {
        title: "Claude 529 Overloaded Fehler: Lösung, 529 vs 429 & Live-Status — StatusTape",
        h1: "Claude 529 Overloaded Fehler: Ursache, 529 vs. 429 & schnelle Lösung",
        description:
          "Unterschied zwischen HTTP 529 overloaded_error und 429 in Claude API & Claude Code, curl-Check und Fallback-Konfiguration.",
        directAnswer:
          "HTTP 529 (overloaded_error) bedeutet globale Überlastung bei Anthropic und zählt nicht gegen dein persönliches Limit (429). Nutze Exponential Backoff oder --fallback-model.",
        faqQ1: "Was unterscheidet Claude HTTP 529 von 429?",
        faqA1: "529 ist eine globale Server-Überlastung ohne Kontingentverbrauch; 429 ist das eigene RPM/TPM-Limit.",
        faqQ2: "Wie umgehe ich 529 in Claude Code?",
        faqA2: "Starte mit --fallback-model oder wechsle per /model und prüfe unten den Live-Status.",
      },
    },
  },
  "openai-429-rate-limit": {
    slug: "openai-429-rate-limit",
    serviceSlug: "openai",
    serviceName: "OpenAI",
    curlCommand: `curl -sS -w "\\nHTTP:%{http_code} Time:%{time_total}s\\n" https://status.openai.com/api/v2/status.json`,
    fallbackSnippet: `# Check Retry-After & remaining quota headers\ncurl -sI https://api.openai.com/v1/models -H "Authorization: Bearer $OPENAI_API_KEY" | grep -iE "x-ratelimit|retry-after"`,
    rows: [
      {
        code: "429 (rate_limit_exceeded)",
        scope: "RPM / TPM / RPD burst limit for your org tier",
        billingImpact: "No tokens billed for rejected call",
        action: "Back off per x-ratelimit-reset-requests / retry-after header",
      },
      {
        code: "429 (insufficient_quota)",
        scope: "Prepaid balance exhausted or hard spend cap hit",
        billingImpact: "Billing balance is $0 or cap reached",
        action: "Top up OpenAI billing credits or route to FreeTape free APIs",
      },
      {
        code: "500 / 503 (server_error)",
        scope: "OpenAI backend outage or regional degradation",
        billingImpact: "Not billed",
        action: "Verify live OpenAI status on StatusTape and enable fallback routing",
      },
    ],
    copy: {
      en: {
        title: "OpenAI API 429 & 500 Errors: Rate Limit vs Insufficient Quota vs Outage — StatusTape",
        h1: "OpenAI HTTP 429 & 500 Errors: Diagnose Rate Limit vs Quota vs Official Outage",
        description:
          "Distinguish OpenAI 429 rate_limit_exceeded, insufficient_quota, and 500/503 outages with curl header checks and live StatusTape telemetry.",
        directAnswer:
          "OpenAI returns HTTP 429 for two distinct reasons: temporary RPM/TPM throttling (rate_limit_exceeded) and empty prepaid credits (insufficient_quota). HTTP 500/503 points to an upstream OpenAI incident—check live status and response headers below before changing code.",
        faqQ1: "Why do I get OpenAI 429 even on the first request?",
        faqA1: "Most first-request 429 errors carry code insufficient_quota because ChatGPT Plus subscriptions do not include API credits; prepaid API billing must be funded separately.",
        faqQ2: "How do I tell if OpenAI 500/503 is a global outage?",
        faqA2: "Inspect StatusTape's live OpenAI dashboard or curl status.openai.com/api/v2/status.json to verify active incidents.",
      },
      zh: {
        title: "OpenAI API 429 / 500 报错排查：限流、余额不足与官方宕机区分 — StatusTape",
        h1: "OpenAI API 429 与 500 报错排查：限流 vs 余额不足 vs 官方宕机",
        description:
          "快速区分 OpenAI 429 rate_limit_exceeded、insufficient_quota 与 500/503 服务端宕机，附 curl 响应头排查命令与实时状态。",
        directAnswer:
          "OpenAI 返回 HTTP 429 分为两种完全不同的原因：并发触发 RPM/TPM 限流（rate_limit_exceeded）与 API 预付余额为 0（insufficient_quota，注意 ChatGPT Plus 会员不含 API 额度）；HTTP 500/503 则通常为官方服务端波动。",
        faqQ1: "为什么第一次调 OpenAI API 就报 429？",
        faqA1: "通常是 insufficient_quota：ChatGPT Plus 订阅不包含 API 额度，需在 platform.openai.com 单独充值或改用 FreeTape 免费替代。",
        faqQ2: "如何判断 500/503 是自己代码问题还是官方崩了？",
        faqA2: "查看下方 StatusTape 实时状态灯或执行 curl 探针，若官方状态为 degraded/outage 即为上游故障。",
      },
      ru: {
        title: "OpenAI API ошибки 429 и 500: лимит, квота или сбой — StatusTape",
        h1: "Ошибки OpenAI API 429 и 500: как отличить лимит от сбоя",
        description: "Разбор ошибок 429 rate_limit_exceeded, insufficient_quota и 500/503 в OpenAI API с проверкой через curl.",
        directAnswer:
          "HTTP 429 в OpenAI означает либо превышение RPM/TPM (rate_limit_exceeded), либо нулевой баланс API (insufficient_quota). Ошибки 500/503 указывают на сбой серверов OpenAI.",
        faqQ1: "Почему 429 появляется на первом запросе?",
        faqA1: "Подписка ChatGPT Plus не включает кредиты API — нужен отдельный баланс API или бесплатные аналоги на FreeTape.",
        faqQ2: "Как проверить, упал ли OpenAI глобально?",
        faqA2: "Проверьте живой статус OpenAI на StatusTape или через curl-команду ниже.",
      },
      ja: {
        title: "OpenAI API 429 / 500 エラー診断：レート制限・残高不足・障害の切り分け — StatusTape",
        h1: "OpenAI API 429 / 500 エラーの切り分けと対処",
        description: "OpenAI 429（rate_limit_exceeded / insufficient_quota）と 500/503 障害の見分け方と curl 確認コマンド。",
        directAnswer:
          "OpenAI の 429 は一時的な RPM/TPM 超過または API クレジット残高不足（ChatGPT Plus とは別課金）です。500/503 は公式側障害の可能性があります。",
        faqQ1: "初回リクエストで 429 が出る理由は？",
        faqA1: "ChatGPT Plus には API クレジットが含まれず insufficient_quota になるためです。",
        faqQ2: "公式障害かどうか確認する方法は？",
        faqA2: "StatusTape の OpenAI ライブステータスまたは下の curl で確認できます。",
      },
      ko: {
        title: "OpenAI API 429 / 500 오류 진단: 속도 제한 vs 잔액 부족 vs 장애 — StatusTape",
        h1: "OpenAI API 429·500 오류 원인 구분 및 해결",
        description: "OpenAI 429 rate_limit_exceeded, insufficient_quota, 500/503 장애 구분과 curl 확인법.",
        directAnswer:
          "OpenAI 429는 일시적 RPM/TPM 초과 또는 API 크레딧 소진(ChatGPT Plus 별도)이며, 500/503은 공식 서버 장애 신호입니다.",
        faqQ1: "첫 요청부터 429가 뜨는 이유는?",
        faqA1: "ChatGPT Plus 구독과 API 크레딧은 별개여서 insufficient_quota가 발생합니다.",
        faqQ2: "공식 장애 여부는 어떻게 확인하나요?",
        faqA2: "아래 StatusTape 실시간 상태와 curl 명령으로 즉시 확인할 수 있습니다.",
      },
      es: {
        title: "Errores OpenAI API 429 y 500: límite, cuota o caída — StatusTape",
        h1: "OpenAI HTTP 429 y 500: cómo distinguir límite de cuota o caída global",
        description: "Diagnostica 429 rate_limit_exceeded, insufficient_quota y 500/503 en OpenAI API con curl.",
        directAnswer:
          "HTTP 429 en OpenAI indica exceso de RPM/TPM o saldo agotado (insufficient_quota); 500/503 apunta a incidente global de OpenAI.",
        faqQ1: "¿Por qué sale 429 en la primera llamada?",
        faqA1: "ChatGPT Plus no incluye créditos API; requiere recarga separada en la consola API.",
        faqQ2: "¿Cómo confirmar si es una caída oficial?",
        faqA2: "Consulta el estado en vivo de OpenAI en StatusTape o ejecuta el curl inferior.",
      },
      de: {
        title: "OpenAI API 429 & 500 Fehler: Rate Limit, Guthaben oder Ausfall — StatusTape",
        h1: "OpenAI HTTP 429 & 500: Rate Limit, Quota und Ausfall unterscheiden",
        description: "Diagnose von OpenAI 429 rate_limit_exceeded, insufficient_quota und 500/503 mit curl.",
        directAnswer:
          "HTTP 429 bedeutet RPM/TPM-Limit oder fehlendes API-Guthaben (insufficient_quota); 500/503 deutet auf eine Störung bei OpenAI hin.",
        faqQ1: "Warum erscheint 429 beim ersten Request?",
        faqA1: "ChatGPT Plus enthält kein API-Guthaben; API-Credits müssen separat aufgeladen werden.",
        faqQ2: "Wie prüfe ich einen globalen OpenAI-Ausfall?",
        faqA2: "Prüfe den Live-Status unten auf StatusTape oder per curl-Befehl.",
      },
    },
  },
  "cloudflare-520-522-524": {
    slug: "cloudflare-520-522-524",
    serviceSlug: "cloudflare",
    serviceName: "Cloudflare",
    curlCommand: `curl -svo /dev/null --resolve example.com:443:<ORIGIN_IP> https://example.com/`,
    fallbackSnippet: `# Compare edge response vs direct origin response\ncurl -sI https://example.com/ | grep -iE "HTTP/|cf-ray|cf-cache-status"`,
    rows: [
      {
        code: "HTTP 520 (Web Server Unknown Error)",
        scope: "Origin returned empty/corrupt response or oversized headers (>16 KB)",
        billingImpact: "Origin/proxy handshake failure",
        action: "Check origin Nginx/app logs for crashes or header bloat, test --resolve",
      },
      {
        code: "HTTP 522 (Connection Timed Out)",
        scope: "Cloudflare edge could not complete TCP handshake with origin (15s)",
        billingImpact: "Firewall/routing block or origin down",
        action: "Verify origin firewall allows Cloudflare IPs and host is reachable",
      },
      {
        code: "HTTP 524 (A Timeout Occurred)",
        scope: "TCP connected, but origin took >100s to return HTTP response",
        billingImpact: "Long-running origin query/worker",
        action: "Move long jobs async or stream early response headers",
      },
    ],
    copy: {
      en: {
        title: "Cloudflare 520, 522 & 524 Errors: Origin vs Edge Debug with Curl — StatusTape",
        h1: "Cloudflare 520, 522 & 524 Errors: Curl Debug & Live Edge Status",
        description:
          "Fix Cloudflare HTTP 520, 522, and 524 errors fast: isolate origin timeouts vs global Cloudflare incidents using curl --resolve and live status.",
        directAnswer:
          "Cloudflare 520 (corrupt/empty origin response), 522 (origin TCP timeout), and 524 (origin HTTP response >100s) usually originate between Cloudflare's edge and your origin server—unless Cloudflare has an active regional outage. Run curl --resolve directly against your origin IP and verify live Cloudflare edge status below.",
        faqQ1: "How do I know if Cloudflare 522 is my server or Cloudflare?",
        faqA1: "Run curl --resolve directly to your origin IP: if direct origin succeeds while the proxied domain returns 522, check firewall rate-limits on Cloudflare IP ranges or live Cloudflare routing incidents.",
        faqQ2: "What is the 100-second limit behind Cloudflare 524?",
        faqA2: "Cloudflare Free/Pro/Business plans wait up to 100 seconds for an HTTP response from the origin before returning 524; offload heavy tasks to async queues.",
      },
      zh: {
        title: "Cloudflare 520 / 522 / 524 报错排查：curl 直连源站与边缘状态 — StatusTape",
        h1: "Cloudflare 520 / 522 / 524 报错：源站超时 vs 边缘故障排查",
        description:
          "快速定位 Cloudflare HTTP 520、522、524 错误：对比三者根因，使用 curl --resolve 直连源站隔离问题并核验 Cloudflare 实时状态。",
        directAnswer:
          "Cloudflare 520（源站返回异常/空响应）、522（源站 TCP 握手 15s 超时）与 524（源站处理超过 100s 超时）多数发生在回源链路，但若遇边缘节点故障也会集中爆发。先用下方 curl --resolve 直连源站 IP 隔离，并核对 Cloudflare 实时状态。",
        faqQ1: "522 和 524 有什么区别？",
        faqA1: "522 是回源 TCP 根本连不上（常见于防火墙拦截 CF IP 或源站挂了）；524 是 TCP 已连通但业务处理超过 100 秒未返回首字节。",
        faqQ2: "怎么快速确认是不是 Cloudflare 节点本身故障？",
        faqA2: "查看响应头 cf-ray 里的机房代码并对照下方 StatusTape 的 Cloudflare 实时组件状态。",
      },
      ru: {
        title: "Ошибки Cloudflare 520, 522 и 524: диагностика через curl и статус — StatusTape",
        h1: "Ошибки Cloudflare 520, 522 и 524: проверка origin через curl и статус",
        description: "Как отличить сбой вашего сервера от сбоя Cloudflare при ошибках 520, 522 и 524 с помощью curl --resolve.",
        directAnswer:
          "Ошибки 520 (пустой/битый ответ origin), 522 (таймаут TCP до origin) и 524 (ответ origin дольше 100с) обычно связаны с каналом до сервера, если нет глобального инцидента Cloudflare.",
        faqQ1: "Чем 522 отличается от 524?",
        faqA1: "522 — не удалось установить TCP-соединение с origin; 524 — соединение есть, но ответ занял больше 100 секунд.",
        faqQ2: "Как проверить, виноват ли сам Cloudflare?",
        faqA2: "Проверьте живой статус Cloudflare ниже и протестируйте сервер напрямую через curl --resolve.",
      },
      ja: {
        title: "Cloudflare 520・522・524 エラー対処：curl 診断とライブ障害状況 — StatusTape",
        h1: "Cloudflare 520 / 522 / 524 エラーの切り分けと curl 診断",
        description: "Cloudflare 520・522・524 の原因の違いと curl --resolve によるオリジン直接検証。",
        directAnswer:
          "520 はオリジン異常応答、522 は TCP タイムアウト、524 は 100 秒応答超過です。curl --resolve でオリジン直接応答を確認し、下の Cloudflare ステータスと照合してください。",
        faqQ1: "522 と 524 の違いは？",
        faqA1: "522 は TCP 接続失敗、524 は接続後に 100 秒以内で応答が返らない状態です。",
        faqQ2: "Cloudflare 側の障害か確認するには？",
        faqA2: "下の StatusTape ライブステータスと cf-ray ヘッダーを確認してください。",
      },
      ko: {
        title: "Cloudflare 520, 522, 524 오류 해결: curl 진단 및 실시간 상태 — StatusTape",
        h1: "Cloudflare 520·522·524 오류 원인 구분 및 curl 진단",
        description: "Cloudflare 520/522/524 오류 차이와 curl --resolve로 오리진 직접 검증하기.",
        directAnswer:
          "520은 오리진 비정상 응답, 522는 TCP 타임아웃, 524는 100초 응답 초과입니다. curl --resolve와 아래 실시간 상태로 원인을 분리하세요.",
        faqQ1: "522와 524의 차이는 무엇인가요?",
        faqA1: "522는 TCP 연결 실패, 524는 연결 후 100초 내 HTTP 응답 미수신입니다.",
        faqQ2: "Cloudflare 자체 장애인지 어떻게 아나요?",
        faqA2: "아래 StatusTape의 Cloudflare 실시간 상태와 cf-ray 헤더를 확인하세요.",
      },
      es: {
        title: "Errores Cloudflare 520, 522 y 524: depuración con curl y estado — StatusTape",
        h1: "Cloudflare 520, 522 y 524: diagnóstico con curl y estado en vivo",
        description: "Aísla fallos de origen frente a incidentes de Cloudflare en errores 520, 522 y 524.",
        directAnswer:
          "520 (respuesta inválida del origen), 522 (timeout TCP) y 524 (respuesta >100s) suelen ocurrir en el origen salvo incidente global de Cloudflare.",
        faqQ1: "¿Diferencia entre 522 y 524?",
        faqA1: "522 falla al conectar TCP con el origen; 524 supera el límite de 100s de respuesta HTTP.",
        faqQ2: "¿Cómo saber si Cloudflare está caído?",
        faqA2: "Comprueba el estado en vivo de Cloudflare en StatusTape y prueba con curl --resolve.",
      },
      de: {
        title: "Cloudflare 520, 522 & 524 Fehler: Curl-Diagnose & Live-Status — StatusTape",
        h1: "Cloudflare 520, 522 & 524 Fehler: Origin-Check per curl & Live-Status",
        description: "Cloudflare 520/522/524 schnell eingrenzen mit curl --resolve und StatusTape Live-Status.",
        directAnswer:
          "520 (ungültige Origin-Antwort), 522 (TCP-Timeout) und 524 (Antwort >100s) liegen meist am Origin-Server, sofern kein Cloudflare-Ausfall vorliegt.",
        faqQ1: "Unterschied zwischen 522 und 524?",
        faqA1: "522 ist ein TCP-Handshake-Timeout, 524 überschreitet das 100-Sekunden-HTTP-Limit.",
        faqQ2: "Wie erkenne ich eine Cloudflare-Störung?",
        faqA2: "Prüfe unten den Live-Status von Cloudflare und teste den Origin direkt via curl --resolve.",
      },
    },
  },
};
