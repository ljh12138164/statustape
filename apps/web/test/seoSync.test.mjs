import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../../..");

const yamlText = fs.readFileSync(path.join(repoRoot, "apps/api/config/services.yaml"), "utf8");
const yamlSlugs = [...yamlText.matchAll(/^\s*-\s+slug:\s*([a-z0-9-]+)\s*$/gm)].map((m) => m[1]);
assert.equal(yamlSlugs.length, 26, `expected 26 slugs in services.yaml, got ${yamlSlugs.length}`);

const localesTs = fs.readFileSync(path.join(repoRoot, "apps/web/src/i18n/locales.ts"), "utf8");
const arrayMatch = localesTs.match(/ALL_SERVICE_SLUGS\s*=\s*\[([\s\S]*?)\]\s*as const/);
assert.ok(arrayMatch, "ALL_SERVICE_SLUGS not found in locales.ts");
const webSlugs = [...arrayMatch[1].matchAll(/"([a-z0-9-]+)"/g)].map((m) => m[1]);
assert.deepEqual(webSlugs, yamlSlugs, "ALL_SERVICE_SLUGS must match services.yaml 1:1");

const metaTs = fs.readFileSync(path.join(repoRoot, "apps/web/src/lib/serviceMeta.ts"), "utf8");
for (const slug of yamlSlugs) {
  assert.ok(metaTs.includes(`slug: "${slug}"`), `SERVICE_META missing slug "${slug}"`);
}

const dictTs = fs.readFileSync(path.join(repoRoot, "apps/web/src/i18n/dict.ts"), "utf8");
for (const locale of ["en", "zh", "ru", "ja", "ko", "es", "de"]) {
  assert.ok(new RegExp(`\\n  ${locale}: \\{`).test(dictTs), `DICT missing locale "${locale}"`);
}

console.log(`seoSync OK: ${yamlSlugs.length} services synced across YAML, locales.ts, serviceMeta.ts, and 7 locales in dict.ts`);
