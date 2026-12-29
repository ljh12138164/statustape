# StatusTape ECS Deployment & Relay Guide

## 1. Shared PostgreSQL 18 Database
On the ECS host (`rss-site_database` network), create the `statustape` database and role:
```sql
CREATE USER statustape WITH PASSWORD 'CHANGE_ME';
CREATE DATABASE statustape OWNER statustape;
```

## 2. Environment File (`/opt/statustape/.env`)
```env
APP_ADDR=:8092
DATABASE_URL=postgres://statustape:CHANGE_ME@postgres:5432/statustape?sslmode=disable
PUBLIC_SITE_URL=https://status.ljhboard.cn
HTTP_FORCE_IPV4=true
CF_RELAY_URL=https://cloud-relay.ljhboard.cn/
CF_RELAY_SECRET=CHANGE_ME
INDEXNOW_KEY=
SCHEDULER_MAX_CONCURRENCY=1
```

## 3. Add Required StatusTape Hosts to `cloudtape-relay`
Verified on Beijing ECS (`cn-beijing`):
- **23 / 26** sources succeed directly over IPv4 (`relay_mode: direct` in `apps/api/config/services.yaml`) in 0.48s–1.43s, so they do **not** consume Cloudflare Worker quota.
- **Only 3 / 26** sources (`gcp-gemini`, `xai`, `cursor`) time out from Beijing ECS and use `relay_mode: cf_worker`. Because `status.cursor.com/api/v2/*` 301-redirects to `status.x.ai/api/compat/*`, `services.yaml` points directly to `status.x.ai` (avoiding `redirect: "manual"` 301 failures).

Append these **2 required hostnames** to `ALLOWED_HOSTS` in `cloudtape/apps/relay/src/index.ts` and redeploy `cloudtape-relay`:

```ts
  // StatusTape required upstream status hosts (gcp-gemini, xai, cursor)
  "status.cloud.google.com",
  "status.x.ai",
```

If any of the 23 direct sources ever becomes unreachable from China ECS later, flip its `relay_mode` to `cf_worker` in `apps/api/config/services.yaml` and add its hostname to `ALLOWED_HOSTS`.

## 4. TLS & Host Install
1. Issue cert for `status.ljhboard.cn` with certbot.
2. Install `deploy/server/deploy-statustape` to `/usr/local/sbin/deploy-statustape` (`chmod 755`).
3. Install `deploy/server/statustape-deploy-gate` and `deploy/server/statustape-deploy.sudoers`.
4. Ensure `/var/cache/nginx/statustape` exists and is writable by Nginx.
