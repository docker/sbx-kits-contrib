# Runbooks

Runnable demos shipped with the Grafana kit. They live at `~/runbooks/` in the
sandbox and use the `grafana-client` library the kit installs and the Grafana
address the kit was given.

## grafana_report.py

Prints a quick health report for the wired Grafana instance - its health
status, its datasources, and its dashboards:

```console
python3 ~/runbooks/grafana_report.py
```

By default this talks to Grafana on the host
(`http://host.docker.internal:3000`) with no token. For a self-hosted Grafana
or Grafana Cloud, the sbx proxy adds the token from the stored `grafana` secret.

## seed_demo.py

Makes the local demo *interesting*: it creates a `sbx-kits-grafana demo`
dashboard in Grafana and fires a burst of queries at Prometheus so the panels
show live movement.

```console
python3 ~/runbooks/seed_demo.py        # ~300 load queries (default)
python3 ~/runbooks/seed_demo.py 500    # more load
```

It prints the dashboard URL - open it on your host (panels refresh every 5s).
Intended for a local Grafana with a self-scraping Prometheus next to it. It
writes a dashboard, so do not run it against a shared Grafana. Override the Prometheus endpoint with `PROM_URL` if
yours isn't at `host.docker.internal:9090`.

To add a runbook, drop a `*.py` in `files/home/runbooks/` - it ships
automatically through `grafana.dockerfile`; no descriptor change is needed.
