FROM jlesage/chromium@sha256:c7127ffbbaf1e364d227a9bd08a1227cb9c3e36d3b21fd04209eab3dda1bf33c
COPY bridge.js /opt/noVNC/app/patool-bridge.js
RUN sed -i 's|</body>|<script type="module" src="app/patool-bridge.js"></script></body>|' /opt/noVNC/index.html

RUN sed -i 's|"DefaultDownloadDirectory": "/config/Downloads"|"DefaultDownloadDirectory": "/output"|' /etc/chromium/policies/managed/managed_policies.json /etc/chromium/policies/managed/managed_policies.json.bk
COPY downloads.json /etc/chromium/policies/recommended/patool-downloads.json
COPY secure-dns.json /etc/chromium/policies/managed/patool-secure-dns.json
RUN version="$(chromium --version | cut -d ' ' -f 2)" && test -n "$version" \
    && printf '{"version":"%s"}\n' "$version" > /opt/noVNC/patool-version.json
