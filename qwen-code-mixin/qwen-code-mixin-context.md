## Qwen Code

Qwen Code (`qwen`) is installed in this sandbox with its own Node runtime
under `/opt/qwen-code`. Run `qwen` for an interactive session, `qwen --yolo`
to auto-approve tool calls, or `qwen -p "<prompt>"` for a one-shot headless
run.

- Model provider keys are never present in the sandbox. Variables such as
  `DASHSCOPE_API_KEY` hold placeholder values, and the host proxy writes the
  real key into requests to the provider's API host. Do not read, print or
  try to "fix" them.
- Qwen Code's configuration is `~/.qwen/settings.json`. The provider and
  model were seeded from the kit's arguments when the sandbox was created.
- Outbound network access is limited by the sandbox's network policy; this
  kit only opens the model provider endpoints. If a request is blocked, say
  so rather than trying to work around it.
