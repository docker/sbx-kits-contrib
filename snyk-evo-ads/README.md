> [!IMPORTANT]
> **This kit has moved.** This is the older Sandbox Kit v2 build. Snyk now
> publishes the current kit on Docker Hub as
> [`snyk/snyk-evo-ads`](https://hub.docker.com/r/snyk/snyk-evo-ads), maintained at
> [github.com/snyk/evo-ads-sbx-kit](https://github.com/snyk/evo-ads-sbx-kit).
> This copy is no longer updated. Please switch to `snyk/snyk-evo-ads`.

# snyk-evo-ads (v2, deprecated)

The current kit uses Sandbox Kit v3 and requires **sbx 0.53.0 or later**:

```bash
sbx run claude \
  --kit snyk/snyk-evo-ads:1.2.0 \
  -e SNYK_COMPONENTS=scan,guard,studio \
  -e SNYK_ADS_PUSH_KEY \
  -e SNYK_TOKEN \
  -e SNYK_TENANT_ID
```

It installs Snyk Agent Scan, Agent Guard and Snyk Studio, and adds Snyk
Dependency Firewall (preview) and corporate CA support through
`SNYK_CORP_CA_PEM`. Components, credentials and troubleshooting are documented
at [github.com/snyk/evo-ads-sbx-kit](https://github.com/snyk/evo-ads-sbx-kit#readme).
