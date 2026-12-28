# Changelog

## [1.3.0] (2026-12-29)

### Features

- Protect selected HTTPS paths with HTTP Basic Auth from **Application → Domains**. Reuse an app's auth profiles across its domains and assign them to exact paths, subtrees, or regular expressions. The first matching rule selects the profile.
- Manage multiple users in each profile and rotate their passwords through proxy sync. Protected paths can also use per-IP rate limits, which run before authentication.

### Upgrade Notes

- Migration 018 adds encrypted storage for auth profiles. Before downgrading, remove all Basic Auth rules and wait for proxy sync. Downgrading deletes the saved profiles.

## [1.2.0] (2026-12-28)

### Features

- Connect ChatGPT to Shipyard MCP through OAuth 2.1 with PKCE and Client ID Metadata Documents. Sign in through Shipyard, select projects and application permissions, and manage each connection under **Settings → MCP access**.
- Keep existing manually issued MCP bearer tokens working while OAuth connections use the same project-level read and write grants. Refresh tokens rotate and replayed refresh tokens revoke the OAuth connection.
- Publish protected-resource and authorization-server discovery metadata for ChatGPT, with authenticated tool discovery and audience-bound OAuth access tokens.

### Upgrade Notes

- Migration 017 adds MCP OAuth connection records and preserves existing manually issued MCP tokens. Backups exclude OAuth credentials and token records, so restored installations require reconnecting ChatGPT and issuing fresh manual tokens.

## [1.1.1] (2026-12-14)

### Features

- See each service application's jobs in a compact list with the source service, schedule, and latest result. Open a job to run it, edit it, or inspect its history and logs.
- Manage named application jobs through MCP with the same actions available in the dashboard. Read job logs and follow a run to the deployment logs for its recorded release when retained.

### Bug Fixes

- Keep the desktop application menu visible while scrolling. On short screens, scroll the menu independently to reach every section.

### Upgrade Notes

- No additional database migration is required when upgrading from 1.1.0.

## [1.1.0] (2026-12-13)

### Features

- Create named jobs from the Jobs tab on a service application's page, including apps deployed directly from a Docker image with Compose. Run jobs on demand or on a cron schedule and inspect their run history and logs.
- Run commands in fresh containers using the current deployment's image, environment, private networks, and mounted volumes, even while the app is stopped. Different jobs can run in parallel. If app replicas use different volumes for the same mount, configure a shared volume before running the job.
- Deploys and rollbacks cancel active jobs before switching releases. Manual starts are blocked during the switch and due scheduled runs are marked skipped. New runs use the newly current release.

### Upgrade Notes

- Upgrading from 1.0.0 applies database migration 016. Existing standalone Job settings and history are preserved.

## [1.0.0] (2026-12-12)

### Features

- Navigate the dashboard with a grouped sidebar and open workspace search directly from the mobile header.
- See resource counts, project logos and recent deployments in a more compact overview. New workspaces can track setup progress as they connect a server and repository and create their first team and project.
- Scan project, application and server cards more easily with resource names beside their icons and key details grouped below.
- Use refreshed light and dark themes across the dashboard, charts and Compose editor. Status badges distinguish pending, healthy and failed operations.

### Bug Fixes

- Keep navigation links accessible on short screens by allowing the sidebar menu to scroll.
- Show the preview environment count without linking to a missing page.

### Upgrade Notes

- No additional database migration is required when upgrading from 0.25.0.

## [0.25.0] (2026-12-11)

### Features

- Use the same section navigation in Settings and on application pages, with a vertical menu on desktop and a grid on smaller screens.
- Start the desktop sidebar collapsed when no preference is saved. Animate the sidebar and page together when expanding or collapsing, and respect reduced-motion preferences.

### Bug Fixes

- Save Local host settings, including public IP addresses and the Docker build proxy, without requiring an SSH authentication method.
- Generate HAProxy request rules before backend selection to eliminate rule-order warnings.

### Upgrade Notes

- No additional database migration is required when upgrading from 0.24.0.

## [0.24.0] (2026-12-09)

### Features

- Manage public ingress IPs per server and grant teams access to individual addresses. Application routes and public previews select a granted IP, with separate hostname maps and certificates for each listener.
- Select a saved SOCKS proxy per server for Docker build client requests, including registry authentication requests. Docker Engine registry traffic continues using the host daemon's proxy configuration.
- Upgrade the managed load balancer to HAProxy 3.5. TLS-terminating HTTPS, gRPC and TCP listeners require TLS 1.3 and prefer hybrid post-quantum ML-KEM key exchange, with classical TLS 1.3 fallback for clients without hybrid support.

### Bug Fixes

- Retry interrupted release cleanup while preserving files changed outside Shipyard, source files without verified ownership, shared images, persistent application volumes and artifacts still needed by running workloads or rollbacks.
- Fence delayed deployment commands after a controller disconnects so superseded operations cannot modify a newer deployment.
- Refresh ingress settings during native platform readiness checks so startup can activate the dashboard listener without leaving health checks pointed at an outdated address.
- Supply the required host utilities in Linux test fixtures and update browser fixtures for ingress address selection.

### Upgrade Notes

- Migration 015 registers each server's primary ingress IP, preserves team access and queues a validated proxy cutover. Downgrading to schema 14 is blocked after ingress addresses have been adopted.
- Existing HAProxy containers require separate recreation with `haproxy:3.5-alpine`; updating Shipyard does not replace them. Remove the obsolete `master-worker` configuration line before starting 3.5 and apply HAProxy settings afterward. Follow [TLS policy and proxy upgrades](https://github.com/AmirHmZz/shipyard/blob/v0.24.0/docs/networking.md#tls-policy-and-proxy-upgrades).
- TLS 1.2 clients can no longer connect to TLS-terminating listeners. PQC protects client-to-HAProxy key exchange; backend connections and certificate signatures are unchanged. TCP passthrough uses the application's TLS policy.

## [0.23.0] (2026-11-24)

### Features

- Let signed-in users create read-only MCP tokens for selected projects they can currently read. Platform administrators can view, revoke, and delete tokens across accounts.
- Manage applications through MCP with separate project grants for configuration, lifecycle, Fresh deploy, and cleanup.
- Let team owners connect GitHub Apps and administrator-configured Gitea hosts. Project operators can use authorized connections for deployments in the owning team, and platform administrators can still grant shared connections to multiple teams.

### Bug Fixes

- Prevent clients and intermediaries from caching authenticated MCP responses.

### Upgrade Notes

- Migration 013 revokes every existing MCP credential and retains its record for administrator cleanup. Create new tokens in **Settings → MCP access** and update each MCP client after the upgrade. Downgrading to schema 12 with data-loss approval deletes user-owned tokens.
- Migration 014 adds application write grants. Existing user-owned tokens keep their secrets and project read scope. Enable write grants in **Settings → MCP access**.

## [0.22.0] (2026-11-21)

### Features

- Redesign **Settings → MCP access** with a copyable HTTPS endpoint, a searchable project picker, and a token list that shows project access, status, and expiry.
- Edit a token's allowed projects in place. Recreate an active, expired, or revoked token on the same record with a new secret and a fresh lifetime. Expired records stay listed until deleted.
- Permanently delete token records from their action menus. Deletion invalidates the credential, and recreation invalidates the previous secret.

### Bug Fixes

- Keep HTTPS certificates available for configured domains during application outages. Ingress now serves distinct error pages for unknown domains and temporarily unavailable applications.
- Preserve healthy ingress targets when individual application networks fail reconciliation.

## [0.21.0] (2026-11-21)

### Features

- Connect Codex and other MCP clients to Shipyard over HTTPS. Seven read-only tools discover applications and runs, read deployment, Job, and current Docker logs, and search retained deployment and Job output.
- Create and revoke expiring MCP tokens under **Settings → MCP access**. Each token grants access only to selected projects. Shipyard requires authentication even for tool discovery.
- Resume an interrupted backup restore by retrying with the same archive, database URL, and data directory. Backup exports now enforce the same size limits as restores.

### Bug Fixes

- Correct Job history pagination, final log replay, and attempt start and timeout tracking. Preserve unsaved Job schedule edits and prompt for a reload when the saved schedule changes.
- Protect releases that active Jobs or rollbacks still need. Retry interrupted release cleanup and allow already-admitted Jobs to finish during the updater's bounded maintenance window.
- Collect disk usage from the configured Docker data directory and show unavailable disk metrics as missing readings.

### Upgrade Notes

- Migration 012 adds MCP credentials and indexes for retained log search. Use System updates, or back up the installation and run `shipyard migrate plan 12` and `shipyard migrate apply 12` before starting the new binary.
- Downgrading to schema 11 discards MCP tokens. Restoring a Shipyard backup also requires issuing fresh MCP tokens.

## [0.20.0] (2026-11-18)

### Features

- Redesign application and Job overviews so status, recent activity, and common actions are easier to find.
- Redesign Job Runs with expandable attempt details and logs. Organize Job Schedules around cron, timezone, retry settings, and upcoming run previews.
- Update server cards to make health and resource usage easier to scan. Add network search by name, server, ID, or subnet and filters for server, type, and status.
- Update automation checkboxes and remove the Deployment workspace card from the sidebar.

### Bug Fixes

- Keep captured Job logs valid when output contains malformed UTF-8, NUL bytes, or a multibyte character at the truncation boundary.
- Correct Job attempt status, start time, and deadline tracking. Allow finished runs to be deleted after container cleanup when remaining logs are unavailable, and record the reason in the attempt history.
- Continue processing scheduled restarts for other replicas when one replica fails. Fix floating-point rounding when a restart interval entered in minutes, hours, or days converts to a whole number of seconds.

### Upgrade Notes

- No additional database migration is required when upgrading from 0.19.0.

## [0.19.0] (2026-11-17)

### Features

- Redesign application Domains with clearer route cards, prominent hostnames and targets, and separate DNS, propagation, certificate, and routing status indicators.
- Present application resource limits in compact service rows with CPU and memory controls, default-setting guidance, and deployment status feedback.
- Organize Automation into service restarts, start/stop schedules, and saved activity with upcoming runs. Add clearer empty states and save feedback.
- Redesign Variables with a configuration list beside its editor on wide screens, readable scope labels, encrypted-secret badges, and a stacked layout on mobile.

### Maintenance

- Update browser assertions for the redesigned route and variable layouts while preserving sync, responsive-width, and secret-leakage checks. Cover long service names and variable values in light and dark themes on desktop and mobile.

### Upgrade Notes

- No additional database migration is required when upgrading from 0.18.0. Existing routes, automation settings, resource limits, and variables are preserved.

## [0.18.0] (2026-11-16)

### Features

- Configure independent restart intervals for each service. Timers use each running replica's last start time and leave stopped applications and replicas stopped.
- Schedule application start and stop actions with multiple five-field cron rules, explicit IANA timezones, and schedule previews. After downtime, apply only the latest missed action; manual controls override earlier occurrences, and Stop wins simultaneous rules.
- Set Docker CPU and RAM limits per service and container replica, including Job applications. Limits apply on the next deployment, and rollback restores the retained release's limits.
- Delete individual finished Job runs or up to fifty selected runs, including their attempt history and logs. Active runs and runs awaiting log capture or container cleanup remain protected.

### Bug Fixes

- Compare Fresh deploy container identities independently of Docker mount-list ordering, avoiding false container-change failures while preserving checks on mount sources and destinations.
- Preserve unsaved automation and resource-limit drafts during background refreshes and flag concurrent settings changes before saving.

### Maintenance

- Prepare the BusyBox image explicitly in automation integration fixtures and avoid repeated registry pulls in the Fresh deploy fixture. Include deployment diagnostics when Fresh deploy integration assertions fail.

### Upgrade Notes

- Migration 011 is required. Back up the installation, inspect `shipyard migrate plan 11`, and apply `shipyard migrate apply 11` before starting the new binary.
- Existing applications have automation disabled and no resource-limit overrides. Empty CPU/RAM fields preserve Compose/default settings. Saving limits does not change running containers.
- Downgrading discards automation settings and application resource-limit overrides; retained releases keep their frozen Docker limits.

## [0.17.0] (2026-11-05)

### Features

- Redesign Monitoring with a resource status summary, clearer chart legends, and a responsive container table showing CPU and memory usage. Charts open to the last hour by default, and longer ranges remain selectable and shareable through the URL.
- Let platform administrators permanently delete other user accounts from Settings. Deletion revokes invitations for the account email and records the action in the audit log.

### Bug Fixes

- Let existing users accept invitations without re-entering their full name. Clarify when an authenticator or recovery code is required and show the recipient email next to the invitation link.

### Maintenance

- Update GitHub Actions used for validation and release publication to Node.js 24.

### Upgrade Notes

- No database migration is required.

## [0.16.0] (2026-11-04)

### Features

- Grant teams access to a whole DNS zone, exact hostnames, or wildcard subdomains for application routes and public PR previews. Shipyard prevents narrowing or revoking a grant while a route or enabled public preview depends on it.

### Bug Fixes

- Show current server health to team members with server access. Detailed metrics remain restricted to platform administrators.
- Use project and application logos as drag handles when reordering cards, leaving the rest of each card available for navigation.

### Upgrade Notes

- Migration 010 preserves existing zone grants as whole-zone access. Apply it before starting the updated binary. Downgrading requires removing scoped grants first.
- Raw DNS record access and replacement of conflicting provider records now require a platform administrator.

## [0.15.0] (2026-11-04)

### Features

- Set per-IP request limits for exact paths and subtrees on HTTPS app domains. HAProxy uses stick tables and returns HTTP 429 when the matching rule exceeds its configured rate. Saving a rule applies it through domain sync without redeploying the app.
- Redesign the application Networking tab to make service connections, active container addresses, and published host ports easier to find.

### Bug Fixes

- Align the application Previews tab and keep drag handles clear of logos on sortable project and application cards.

### Upgrade Notes

- No database migration is required. Rate limiting is opt-in. Counters are local to each HAProxy instance and may reset on reload.

## [0.14.0] (2026-10-31)

### Features

- Show Compose service names and replica numbers in the runtime Logs selector, with container names or shortened IDs as fallbacks. Log connections continue using full container IDs, and switching services resets the displayed output and resumes following new logs.

### Bug Fixes

- Fix service discovery for Git applications using inline Compose. Adding routes and configuring networking now use the saved Compose document with the selected repository build context, matching deployment behavior without overwriting repository files.
- Use normalized Compose file and build-context paths when discovering services for Direct Compose applications.

### Upgrade Notes

- No database migration is required. Existing applications and routes retain their configuration. After upgrading, retry service discovery when adding a route or configuring networking for an inline Compose application.

## [0.13.0](https://github.com/AmirHmZz/shipyard/compare/v0.12.0...v0.13.0) (2026-10-30)

### Bug Fixes

- Skip superseded release runs after force-pushes, including validated commits removed from branch history. Recheck the current branch before publishing completed builds.
- Allow validated releases to replace an existing version's tag, notes, images, and assets. Exclude the version being rebuilt from predecessor migration checks.

### Upgrade Notes

- No new database migration is required. Existing installations remain pinned to their recorded image digests until explicitly updated.

## [0.12.0](https://github.com/AmirHmZz/shipyard/compare/v0.11.0...v0.12.0) (2026-10-30)

### Features

- Upload, replace, and remove project and application logos from their settings. PNG, JPEG, and WebP images up to 2 MiB and 16 megapixels are normalized to PNG within 256×256 pixels, displayed on cards and headings, and stored in the database with normal backup coverage. Missing or unavailable logos fall back to the existing icons.
- Reorder project cards and application cards with dedicated drag handles, touch input, or the keyboard. Project order is shared across the workspace; application order is shared within each environment. Read-only cards remain available as drop targets, and failed saves restore the previous order.
- Show Compose service names and replica numbers in the container terminal selector, with container names or shortened IDs as fallbacks. Connections continue using full container IDs; replacing the selected container disconnects the terminal and selects the first available container.

### Bug Fixes

- Reuse a Compose image built by one service in other services declaring the same image name, instead of trying to pull that image from a registry. Build the image once and pin all consumers to it; require the builder's profile to be enabled and reject ambiguous image names with multiple builders.
- Publish release notes from the matching versioned changelog section instead of GitHub-generated compare-link-only notes. Expand earlier changelog entries and remove the obsolete Release Please footer.

### Upgrade Notes

- Migration 009 adds uploaded logos and shared card-order metadata. Existing cards retain creation order until reordered; new cards append to their group. Logo and ordering changes do not change application configuration versions or trigger deployments.
- Use the normal encrypted backup and migration process before upgrading. Downgrading across migration 009 discards uploaded logos and custom ordering while preserving deployment configuration and application data.

## [0.11.0](https://github.com/AmirHmZz/shipyard/compare/v0.10.0...v0.11.0) (2026-10-29)

### Features

- Allow Git applications using Compose to keep their Compose YAML in Shipyard while checking out the selected repository, branch and build context. Inline documents are encrypted and snapshotted for deployments and previews; relative Dockerfiles and repository files remain available without overwriting repository Compose files.
- Remove domains, Shipyard-owned DNS records, service networking settings and published ports for removed or renamed Compose services after rendering, before building images. Cleanup is audited, retryable and protected against concurrent edits; rollback and recovery cannot restore deleted routes.

### Bug Fixes

- Fix application deletion immediately after saving a new name. Update the cached application from the save response, reset stale confirmation input and use the same case-sensitive, Unicode-normalized whitespace matcher for confirmation and submission.
- Preserve the reader's position in deployment, container and job logs when new output arrives or the 2,000-line buffer rotates. Scrolling up pauses following; returning to the bottom or selecting **Jump to latest** resumes it without resetting horizontal scroll.

### Upgrade Notes

- No database migration is required. Existing Git applications continue reading Compose from the repository unless inline mode is selected; direct Compose applications retain their existing behavior.
- Service renames are treated as removal plus addition: settings are not transferred to the new service name. Cleanup remains effective if a later build or deployment fails. Declared services in disabled profiles, shared or external Docker networks, persistent data and unrelated services are preserved.

## [0.10.0](https://github.com/AmirHmZz/shipyard/compare/v0.9.0...v0.10.0) (2026-10-25)

### Features

- Add administrator-only **Attach Shipyard** and **Detach Shipyard** controls for shared Docker bridges on Local host. The control plane can reach private applications, including SOCKS proxies, using their network hostnames and container ports.
- Persist attachment choices in the database and restore them at startup and every 15 seconds, including after container recreation and system updates. Show observed connection status, errors and retry controls; pending attachments can be cancelled.
- Protect Shipyard's installation and dashboard ingress networks, verify Docker host and network ownership before changing connections, and prevent removal of networks still used by the control plane.

### Upgrade Notes

- No database migration or installation Compose changes are required. Existing installations retain their current network attachments until an administrator selects a shared network.
- Control-plane attachments require a native Linux installation with Local host enabled. Attach the application's service to the same shared network in its **Networking** tab before using its network hostname in an integration.

## [0.9.0](https://github.com/AmirHmZz/shipyard/compare/v0.8.0...v0.9.0) (2026-10-25)

### Features

- Add reusable administrator-managed SOCKS5/SOCKS5H proxies with encrypted credentials and independent Direct/proxy selection for ACME, DNS providers, and notifications.
- Add an administrator-only Monitoring section for servers and applications, including active Job attempts, with CPU, memory, storage, network and disk I/O charts, container details, and up to 30 days of history.
- Add alert defaults and per-resource inherit, override, or disabled policies, selected notification destinations, persistent incidents, and durable firing/recovery deliveries. Settings → Alerts now opens Monitoring.
- Add Telegram and Bale notification integrations with explicit test deliveries, API error handling, and scheduled retries for rate limits. Saving an integration sends no notification.

### Bug Fixes

- Restrict metrics APIs and existing metric cards to administrators, preserve missing measurements as gaps, and prevent false availability/recovery alerts for idle Jobs, intentional stops, and unavailable counters.
- Preserve generated API contract fixtures during formatting and update browser fixtures for proxy-aware DNS tests and notification delivery status.

### Upgrade Notes

- Migration 008 adds monitoring policies, incidents, and counter baselines. Existing server alert defaults and webhook destinations are preserved; application alerts start disabled.
- New measurements begin collecting after upgrade, without historical backfill. Metrics and resolved incidents are retained for 30 days.
- Downgrading across migration 008 discards monitoring policies, incidents, baselines, saved proxies, messenger connections, and certificate proxy settings. Use the normal encrypted backup and migration process before changing versions.

## [0.8.0](https://github.com/AmirHmZz/shipyard/compare/v0.7.0...v0.8.0) (2026-10-23)

### Features

- Add Job applications for tasks that run to completion, using Dockerfiles, Git-backed Compose, or direct Compose. Deploy prepares an immutable release; Run now and Run again execute that release without starting unrelated Compose dependencies.
- Add optional cron schedules with explicit timezones, upcoming-occurrence previews, per-attempt timeouts, and configurable retries. Permit one active run per application, skip overlapping or missed occurrences, and retain the original release and environment across retries.
- Show run history, attempts, exit codes, replayable logs, retry countdowns, and durable cancellation. Recover interrupted connections by inspecting the same attempt container, preserve named volumes, and clean up attempt containers and networks after capturing final output.
- Add job success, failure, and timeout webhook events. Use explicitly selected release versions and publish tags only after validation, replacing Release Please automation.

### Upgrade Notes

- Migration 007 adds job settings, executions, attempts, and logs. Existing applications remain Services and are not scheduled automatically; workload type is fixed when an application is created.
- Job schedules start disabled. Jobs do not support public routes, published ports, fixed addresses, replicas, previews, or Fresh deploy. Stop and remove Job applications before downgrading across migration 007, which discards job configuration and history.

## [0.7.0](https://github.com/AmirHmZz/shipyard/compare/v0.6.0...v0.7.0) (2026-10-22)

### Features

- Add a collapsible desktop sidebar with a saved browser preference, compact icon navigation, mobile navigation controls, and the running product version.
- Add an explicit readiness policy. New applications can become ready when their containers are running; operators can enable additional Docker-health, routed-port, and HTTP checks when required.
- Show observed DNS, certificate, and routing states with actionable errors and retry controls. Add typed OpenAPI response/request contracts and shared backend/frontend fixtures to catch API drift.

### Upgrade Notes

- No database migration is added. Existing applications and retained releases keep their checked-readiness behavior when no policy is saved; rollback restores the retained release's policy. Switching off additional checks preserves their saved definitions.

## [0.6.0](https://github.com/AmirHmZz/shipyard/compare/v0.5.0...v0.6.0) (2026-10-22)

### Features

- Add reusable administrator-managed registry credentials with encrypted passwords and team grants. Automatically select matching credentials for private image pulls and Dockerfile builds, including normalized Docker Hub hostnames.
- Add durable application Stop controls that cancel queued/running deployment work, stop managed containers without deleting persistent data, and pause automatic deployments until an explicit Start, Deploy, or Rollback.
- Retain live startup output, readiness transitions, and bounded failure diagnostics in deployment history, including exit codes, restarts, out-of-memory status, health-check output, and recent container logs.
- Centralize frontend API validation, error notifications, and optimistic cache rollback, and run independent validation suites in parallel.

### Upgrade Notes

- Migration 006 adds durable stop intent and cancellation generations. Legacy per-application registry credentials are migrated into reusable integrations after the encryption key is verified; conflicting credentials require operator resolution.
- Downgrading discards stop intent and requires a compatible backup for legacy registry settings. The saved automatic-deployment preference is preserved when an application is stopped.

## [0.5.0](https://github.com/AmirHmZz/shipyard/compare/v0.4.0...v0.5.0) (2026-10-19)

### Features

- Move the dashboard to React Router framework SPA routes while preserving Go-embedded delivery, direct URL navigation, and lazy loading for editors, terminals, and charts. Organize feature routes around a typed API and form layer.
- Replace generic application-port controls with explicit service readiness checks and preview-routing settings, including private previews without public routes or DNS configuration.
- Add an application Volumes tab with ownership-aware inventory, mount details, data usage, retained volumes, and partial-server failure reporting.
- Add container-log clearing without interrupting streaming, deduplicate replayed deployment events, and preserve distinct events with identical text. Improve provider/repository labels, tabs, and configuration layout.

### Upgrade Notes

- No database migration is added. Legacy readiness and preview settings remain compatible. Container and deployment logs retain complete diagnostic output; sensitive values may appear in logs and should be handled accordingly.

## [0.4.0](https://github.com/AmirHmZz/shipyard/compare/v0.2.0...v0.4.0) (2026-10-18)

### Features

- Publish the deployment lifecycle controls prepared for 0.3.0: durable cleanup and retries for inactive deployments, and a confirmed Fresh deploy action for resetting application-owned volumes before recreating a deployment.
- Group application lifecycle actions in a Deploy dropdown, improve hierarchy breadcrumbs, tabs, loading indicators, repository branding, and dashboard spacing, and render System updates release notes as Markdown with raw HTML disabled.

### Upgrade Notes

- This is the next published release after 0.2.0; the prepared 0.3.0 release was not published. No new database migration is added.
- Fresh deploy can permanently remove application-owned volume data and requires confirmation. Bind-mounted data and external/shared volumes remain protected; control-plane backups do not contain application-volume data.

## [0.3.0] (2026-10-18)

### Features

- Prepare inactive-deployment deletion with durable cleanup, failure reporting, and retry controls. Protect active releases and resources still needed by other deployments.
- Add Fresh deploy with an explicit volume-reset confirmation and safe failure handling, a grouped Deploy action menu, richer application navigation, and Markdown release-note rendering.

### Release Notes

- This version was prepared but not published as a GitHub release. Its product changes were included in 0.4.0.

## [0.2.0](https://github.com/AmirHmZz/shipyard/compare/v0.1.0...v0.2.0) (2026-10-18)

### Features

- Add planned remote-server removal with a live ownership inventory, expiring approval, exact-name confirmation, durable cleanup, retry controls, and SSH connection repair. Preserve unrelated workloads, shared resources, and application data outside the approved removal plan.
- Test DNS-provider credentials before saving and simplify domain setup around zone selection and relative subdomains. Identify routes by their full domain rather than a separately editable name.
- Scope application environments to the selected project, simplify repository and branch selection, and show build-context-aware file labels.
- Separate readable runtime variables from encrypted secrets, with edit, delete, and conversion controls plus inheritance across teams, projects, environments, applications, and previews. Improve loading behavior and form state handling.

### Bug Fixes

- Verify each platform image manifest independently during release publication instead of depending on mixed manifest output.

### Upgrade Notes

- Migration 004 replaces custom route names with domain-based identities; migration 005 adds ordinary runtime variables while preserving encrypted secrets. Review migration impacts and take an encrypted backup before upgrading.
- Server deletion permanently removes the approved application-owned volumes. Ordinary project/application deletion continues preserving persistent volumes. Downgrading across migration 005 discards ordinary runtime variables while preserving encrypted secrets.

## 0.1.0 (2026-10-17)

### Features

- Introduce a self-hosted Docker deployment platform with a Go control plane, React/TypeScript dashboard, HAProxy routing, and native Linux installers and images for AMD64 and ARM64.
- Deploy Dockerfiles, Git-backed Compose, and dashboard-edited direct Compose on the local Docker host or remote servers over SSH. Retain immutable releases, deployment/runtime logs, exact-image rollback, metrics, and container terminals.
- Connect GitHub Apps or Gitea accounts, trigger deployments from Git changes, and create application-scoped pull-request previews.
- Manage Cloudflare and ArvanCloud DNS zones and records, Shipyard-owned application DNS records, automatic application certificates, HTTPS/gRPC routes, dedicated TCP listeners, and service networking.
- Organize teams, projects, and environments with scoped permissions, invitations, optional TOTP, encrypted credentials, application variables, and administrator-managed published ports.
- Provide encrypted control-plane backups and manual System updates with reviewed migration plans, required backups, guarded upgrades/downgrades, and recovery support. Publish digest-pinned installation assets, checksums, and a machine-readable release manifest.

### Bug Fixes

- Make Linux validation fixtures independent of checkout paths and DNS search suffixes.

### Upgrade Notes

- This is the first published release and has no preceding version-change step. Control-plane backups exclude remote application-volume data and release images; application rollback preserves volumes and does not reverse application database migrations.
