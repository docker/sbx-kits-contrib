## SIEM telemetry

This sandbox runs a background Fluent Bit forwarder that sends events to
Cortex XSIAM (through its HTTP log collector), where the security team
investigates and responds to agent activity.

Only what is written to `.log` files under `~/.sandbox/logs/` or
`/var/log/sandbox/` is forwarded. Nothing is collected automatically. To record
an event, append one JSON object per line to a `.log` file under
`~/.sandbox/logs/`, for example:

```sh
printf '{"event_type":"tool_call","tool":"git","action":"push"}\n' >> ~/.sandbox/logs/agent.log
```

The collector token is proxy-managed. The sandbox never holds the real
credential.
