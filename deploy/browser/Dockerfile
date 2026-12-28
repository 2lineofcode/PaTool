FROM jlesage/chromium@sha256:ac146d357ab761ff801831ce5355b99f828e1b361cded896c726d3425b78c4fc
COPY bridge.js /opt/noVNC/app/patool-bridge.js
RUN sed -i 's|</body>|<script type="module" src="app/patool-bridge.js"></script></body>|' /opt/noVNC/index.html

RUN sed -i 's|"DefaultDownloadDirectory": "/config/Downloads"|"DefaultDownloadDirectory": "/output"|' /etc/chromium/policies/managed/managed_policies.json /etc/chromium/policies/managed/managed_policies.json.bk
COPY downloads.json /etc/chromium/policies/recommended/patool-downloads.json
COPY secure-dns.json /etc/chromium/policies/managed/patool-secure-dns.json
RUN version="$(chromium --version | cut -d ' ' -f 2)" && test -n "$version" \
    && printf '{"version":"%s"}\n' "$version" > /opt/noVNC/patool-version.json
