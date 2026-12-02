# Patool preferences

- Desktop-only application. Ignore mobile layouts; do not maintain or test mobile views unless explicitly requested.
- Keep the mini sidebar at the left screen edge, full-width content, and compact list layout.
- Use shadcn/ui and Hugeicons; preserve System / Dark / Light theme selection.
- Bind application listeners to `0.0.0.0` and verify access through the server reachable IP.
- After a fix, rebuild as needed and restart the affected running services. Verify the fix after restart.
