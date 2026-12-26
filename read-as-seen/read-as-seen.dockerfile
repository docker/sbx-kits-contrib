# syntax=docker/dockerfile:1
# The reader gets a root filesystem of its own, because a PDF parser fed a
# stranger's file is the part most worth locking in. /usr/local/bin/read-as-seen
# starts it there with bubblewrap: no network, no home, no environment, and one
# read-only file from outside. Debian's su, mount and friends come along with the
# root filesystem, so their setuid bits are dropped: nothing here needs them.
FROM debian:13-slim AS root
RUN apt-get update \
 && apt-get install -y --no-install-recommends bubblewrap python3-venv tesseract-ocr tesseract-ocr-eng \
 && python3 -m venv /opt/venv \
 && /opt/venv/bin/pip install --no-cache-dir pypdfium2==5.16.0 pillow==13.0.0 \
 && rm -rf /var/lib/apt /var/cache /var/log /usr/share/doc /usr/share/man /usr/share/locale /root/.cache \
 && find / -xdev -type f -perm /6000 -exec chmod a-s {} +
COPY files/opt/read_as_seen.py /opt/read_as_seen.py

# The overlay stays out of the agent's home and brings its own libraries, so it
# needs nothing from the base it lands on.
FROM scratch
COPY --from=root / /opt/read-as-seen/root/
COPY files/usr/local/bin/read-as-seen /usr/local/bin/read-as-seen
