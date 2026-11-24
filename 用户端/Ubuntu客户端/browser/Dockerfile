FROM debian:bookworm-slim

ARG DEBIAN_FRONTEND=noninteractive
ENV HOME=/home/browser \
    DISPLAY=:1 \
    LANG=C.UTF-8

# Use a China-accessible Debian mirror; deb.debian.org is very slow on Tencent Cloud.
RUN set -eux; \
    if [ -f /etc/apt/sources.list ]; then \
      sed -i 's|deb.debian.org|mirrors.tencentyun.com|g; s|security.debian.org|mirrors.tencentyun.com|g' /etc/apt/sources.list; \
    fi; \
    if [ -f /etc/apt/sources.list.d/debian.sources ]; then \
      sed -i 's|deb.debian.org|mirrors.tencentyun.com|g; s|security.debian.org|mirrors.tencentyun.com|g' /etc/apt/sources.list.d/debian.sources; \
    fi

# Minimal pixel-streaming stack: Xvfb -> x11vnc -> websockify/noVNC.
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl \
      chromium fluxbox fonts-noto-cjk tini xauth x11-utils \
      xvfb x11vnc novnc websockify socat \
    && rm -rf /var/lib/apt/lists/*

RUN useradd -m -u 1000 -s /bin/bash browser \
    && mkdir -p /profile /opt/browser \
    && chown -R browser:browser /home/browser /profile /opt/browser

COPY entrypoint.sh /opt/browser/entrypoint.sh
COPY start-chromium.sh /opt/browser/start-chromium.sh
COPY vnc_embed.html /usr/share/novnc/vnc_embed.html
RUN chmod 0755 /opt/browser/*.sh

USER browser
WORKDIR /home/browser
EXPOSE 6080 6081 9222

ENTRYPOINT ["/usr/bin/tini", "--", "/opt/browser/entrypoint.sh"]
