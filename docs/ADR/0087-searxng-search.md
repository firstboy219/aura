# ADR-0087: Self-hosted SearXNG as the first web.search backend

Status: accepted (owner, 2026-12-09: "penyempurnaan pada aura agar lebih unggul dari hermes")

## Context
web.search scraped result pages (Yahoo/DuckDuckGo HTML over HTTP, then Bing/DuckDuckGo in the isolated browser, then Wikipedia).
The AURA-vs-Hermes run of 2026-11-11 lost two of eleven tasks to the search engine alone: "3 largest cities per Wikipedia" got hat
shops and a drug name, "Antam gold price" got dental amalgam. Scraping is also brittle (layout changes, bot walls, HTTP 403).

## Decision
- New provider `searxng`: the Core calls a self-hosted SearXNG instance's JSON API (`/search?format=json`). SearXNG queries several
  engines (Google, DuckDuckGo, Bing, Brave, Wikipedia, …) and merges and ranks their answers.
- `tools.web.search.searxng_url` (and optional `searxng_engines`). With provider `chromium` and a searxng_url, SearXNG is tried first
  and the existing scraping chain stays as the fallback (FirstWithResults), so an outage of SearXNG costs nothing but speed.
- The endpoint comes only from the operator's configuration; the model supplies the query text and nothing else. The client therefore
  may reach the private address of the SearXNG container without opening an SSRF path; it follows no redirects and reads at most
  4 MiB. Result URLs are still fetched through web.fetch and its Guard; result text stays untrusted content.
- Deployment: container `aura-searxng` on `aura-net` (alias `searxng`), no published port, limiter off (only AURA can reach it),
  safe search on, JSON format enabled. No API key, no paid service.

## Consequences
- Verified on the host 2026-12-09: both failing queries now return the right sources first (id/en Wikipedia city lists;
  logammulia.com) in about 1 s, against several seconds and wrong results before.
- One more container to keep updated (`searxng/searxng`). Upstream engines may still rate-limit SearXNG; the fallback chain covers it.
