#!/usr/bin/env python3
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
DIST = ROOT / "apps" / "web" / "dist"
NGINX_CONF = ROOT / "deploy" / "server" / "status.ljhboard.cn.conf"
COMPOSE = ROOT / "deploy" / "compose.yaml"


def check_nginx() -> None:
    text = NGINX_CONF.read_text(encoding="utf-8")
    required = [
        "zone=statustape_mcp",
        "zone=statustape_mcp_active",
        "zone=statustape_api_req",
        "keys_zone=statustape_api",
        "/www/server/panel/vhost/cert/news.ljhboard.cn/fullchain.pem",
        "location /internal/",
        "return 404;",
        "client_max_body_size 16k;",
        "$statustape_want_md",
        "@statustape_md",
        "127.0.0.1:18092",
    ]
    for token in required:
        assert token in text, f"nginx conf missing required token: {token}"
    assert "cloudtape_" not in text, "nginx conf must not reuse cloudtape_* zone names"
    assert "pricetape_" not in text, "nginx conf must not reuse pricetape_* zone names"


def check_compose() -> None:
    text = COMPOSE.read_text(encoding="utf-8")
    assert "127.0.0.1:18092:8092" in text, "compose.yaml must bind 127.0.0.1:18092:8092"
    assert "mem_limit: 96m" in text, "compose.yaml must cap mem_limit to 96m"
    assert "rss-site_database" in text, "compose.yaml must attach to shared rss-site_database network"


def check_dist() -> None:
    if not DIST.exists():
        print("WARN: apps/web/dist not found; skipping dist HTML assertions")
        return
    required_pages = [
        DIST / "index.html",
        DIST / "zh" / "index.html",
        DIST / "ru" / "index.html",
        DIST / "ja" / "index.html",
        DIST / "ko" / "index.html",
        DIST / "es" / "index.html",
        DIST / "de" / "index.html",
        DIST / "status" / "openai" / "index.html",
        DIST / "ru" / "status" / "openai" / "index.html",
        DIST / "rankings" / "index.html",
        DIST / "compare" / "index.html",
        DIST / "mcp-guide" / "index.html",
        DIST / "about" / "index.html",
    ]
    for p in required_pages:
        assert p.exists(), f"missing built page: {p}"
        html = p.read_text(encoding="utf-8")
        assert "/internal/" not in html, f"public HTML must never link /internal/: {p}"
        assert 'hreflang="ru"' in html, f"missing ru hreflang in {p}"
        assert 'hreflang="x-default"' in html, f"missing x-default hreflang in {p}"


def main() -> int:
    check_nginx()
    check_compose()
    check_dist()
    print("StatusTape release packaging checks PASSED.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
