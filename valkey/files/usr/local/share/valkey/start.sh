#!/bin/sh
# Starts the sandbox's Valkey server and waits until it answers. Safe to run
# again: it does nothing when the server is already up.
set -eu

port="${VALKEY_PORT:-6379}"
data=/home/agent/.local/share/valkey

ping() {
  [ "$(timeout 2 valkey-cli -h 127.0.0.1 -p "$port" ping 2>/dev/null)" = PONG ]
}

if ping; then
  exit 0
fi

umask 077
mkdir -p "$data"

if valkey-server /etc/valkey/valkey.conf --port "$port"; then
  # Loading a large data file delays the first answer.
  i=0
  while [ "$i" -lt 60 ]; do
    if ping; then
      exit 0
    fi
    i=$((i + 1))
    sleep 0.5
  done
fi

echo "valkey: the server did not start on port $port. Last lines of $data/valkey.log:" >&2
tail -n 5 "$data/valkey.log" >&2 || true
exit 1
