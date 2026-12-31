#!/usr/bin/env python3
"""Print a quick health report for the wired Grafana instance.

Ships with the grafana kit. Uses the grafana-client library that the kit
installs and the address the kit was given, so it works against a local,
self-hosted or Grafana Cloud instance with no arguments.

Usage (inside the sandbox):
    python3 ~/runbooks/grafana_report.py
"""
import os
import sys

# sbx leaves an IPv6 "[::1]" entry in NO_PROXY that breaks the HTTP client's
# proxy-bypass matching, so calls to host.docker.internal get routed through the
# sandbox egress proxy and dropped. Strip it before any client is created.
for var in ("NO_PROXY", "no_proxy"):
    if var in os.environ:
        os.environ[var] = ",".join(e for e in os.environ[var].split(",") if e.strip() != "[::1]")

from grafana_client import GrafanaApi

# GRAFANA_URL is set by the login shell. Outside one, build it from the parts.
url = os.environ.get("GRAFANA_URL") or "{}://{}{}".format(
    os.environ.get("GRAFANA_SCHEME", "http"),
    os.environ.get("GRAFANA_HOST", "host.docker.internal:3000"),
    os.environ.get("GRAFANA_PATH", ""),
)
token = os.environ.get("GRAFANA_SERVICE_ACCOUNT_TOKEN") or os.environ.get("GRAFANA_API_KEY")

# The kit puts no token in the sandbox: the sbx proxy adds the stored one to
# requests to the configured host. A token you export yourself is used directly,
# for example for a local Grafana, which the proxy does not sit in front of.
# grafana-client joins paths onto the URL as is, so a subpath needs its slash.
api_url = url.rstrip("/") + "/"
if token:
    grafana = GrafanaApi.from_url(url=api_url, credential=token)
else:
    grafana = GrafanaApi.from_url(url=api_url)


def main():
    print(f"Grafana: {url}")
    print(f"Health:  {grafana.health.check()}")

    print("\nDatasources:")
    datasources = grafana.datasource.list_datasources()
    if datasources:
        for ds in datasources:
            print(f"  - {ds['name']} ({ds['type']})")
    else:
        print("  (none)")

    print("\nDashboards:")
    dashboards = grafana.search.search_dashboards(type_="dash-db")
    if dashboards:
        for d in dashboards:
            print(f"  - {d.get('title')}  [{d.get('uid')}]")
    else:
        print("  (none)")


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:  # noqa: BLE001 - surface a friendly hint, not a traceback
        print(f"Could not reach Grafana at {url}: {exc}", file=sys.stderr)
        print(
            "Check the kit's host and scheme arguments and, if your Grafana needs a "
            "token, that you stored one on the host with `sbx secret set grafana`.",
            file=sys.stderr,
        )
        sys.exit(1)
