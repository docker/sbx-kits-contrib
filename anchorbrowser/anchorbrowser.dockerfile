# syntax=docker/dockerfile:1
FROM busybox:1.37 AS overlay
COPY files/ /out/
COPY skills/anchorbrowser.md /out/usr/share/anchorbrowser/skills/anchorbrowser/SKILL.md
COPY skills/anchorbrowser-mcp.md /out/usr/share/anchorbrowser/skills/anchorbrowser-mcp/SKILL.md
RUN find /out -type d -exec chmod 0755 {} + \
 && find /out -type f -exec chmod 0644 {} + \
 && chmod 0755 /out/usr/local/bin/*

FROM scratch
COPY --from=overlay /out /
