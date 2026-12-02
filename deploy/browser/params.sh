#!/bin/sh
# The image's PID-only check requires SYS_ADMIN even when user namespaces work.
printf '%s\n' '--start-maximized' '--no-first-run' '--user-data-dir=/config/chromium'
