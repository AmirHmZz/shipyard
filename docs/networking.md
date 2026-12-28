# Configuration pages and container networking

Long forms live under `/configure/{kind}/{id-or-new}`; application networking, variables and previews live in the application workspace. Cancel returns to the originating page. Navigation away from edited forms asks before discarding changes. DNS record creation/editing also has a direct URL. Short confirmations and one-time secrets remain dialogs.

Connect DNS zones from **DNS & domains → Add zone**. Select a Cloudflare/ArvanCloud connection and choose an available provider domain. Shipyard verifies that provider ID server-side and uses its canonical domain as the zone name. Already connected domains are excluded. Provider credentials are configured separately under Integrations.

Routes select a connected zone and optional subdomain/wildcard. The full hostname identifies each route; there is no separate custom route name. HTTPS and gRPC terminate TLS and always redirect HTTP; gRPC uses h2c inside Docker. TCP uses a dedicated listener with termination or passthrough. Plaintext TCP, HTTP-only routes, path routing and backend TLS settings are rejected. Compose target services come from the resolved source; discovery returns names and replica counts without interpolated secrets. Deployment checks the immutable source again.

In **DNS & domains → Team access**, a platform administrator can give a team **Whole zone** access or list specific hostnames such as `api.example.com` and `*.preview.example.com`. Wildcards cover subdomains at any depth and exclude the base hostname. Grants cover application routes and public PR previews. Raw DNS records and replacement of conflicting provider records require a platform administrator. Before removing coverage, remove affected routes and disable or reconfigure affected public previews.

In **Servers → Ingress IPs**, register public IPv4 or IPv6 addresses assigned to the host and grant them to teams. A route selects one granted IP and publishes one matching A or AAAA record. Public previews use the IP selected in the application’s preview settings. Shipyard blocks removal and grant revocation while a route or preview still uses the address. Provider NAT mappings are outside this feature.

After changing a route’s IP, clients may still connect to its previous address until cached DNS expires. If a conflicting record was managed outside Shipyard, a platform administrator can review and replace it from the route card.

## HTTP Basic Auth and rate limits

In **Application → Domains**, create an **Auth profile** with one or more users. Edit an HTTPS route and add a rule that selects a profile from that app. You can reuse the profile on several routes. Move rules up or down to set precedence. The first matching rule chooses the profile. A missing or incorrect password returns HTTP 401. Shipyard removes its Authorization header before forwarding a protected request.

Match an exact path, a path and its descendants, or a regex such as `^/admin(/|$)`. Matching is case-insensitive and uses the decoded URL path without the query string. For auth, a path with a trailing slash has the same protection as the path without it. Regex patterns start with `^/`. They support plain groups and alternatives, with up to 16 alternatives and one repeated character per alternative. On domains with auth rules, Shipyard rejects ambiguous path forms such as encoded slashes, repeated slashes, and dot segments. Decoded paths on these domains must use common ASCII URL path characters and fit within 4,096 bytes.

Edit a profile to rotate a password or remove a user. An empty password field keeps the existing password for that username. Credential changes apply through proxy sync. Remove all route assignments and wait for sync before deleting a profile. Apply rules separately to alternate hostnames, including preview domains.

The route editor also supports **Rate limits** for exact paths and subtrees. Limits count the connecting IP and return HTTP 429 when the configured rate is exceeded. Traffic sent directly to Shipyard is counted by visitor IP. HAProxy checks the rate limit before verifying Basic Auth when both rules match.

## Readiness and preview routing

Application creation does not require a generic application port. Optional HTTP readiness checks specify a service, container port and path in application settings, for both Git and Direct Compose. Every replica must pass; private services are probed without publishing a port. Container state, Docker health checks and routed-port checks still apply. The default deadline is 120 seconds (maximum 1800), with three-second network probes and a one-second retry interval. Legacy application/release port and path settings remain readable for rollback compatibility; editing replaces them with explicit checks.

PR previews can inherit the application's HTTP/gRPC routes, use an explicit service and port, or stay private. Without eligible routes, choose an explicit target or private mode before enabling previews. Private previews do not require DNS settings. Direct Compose has no PR previews.

## Application volumes and logs

The application's **Volumes** tab shows owned named and anonymous Docker volumes across configured and retained-release servers, including attributable unused storage. It excludes external/shared volumes and bind mounts. Sizes come from Docker's usage API over the existing transport, are cached for 30 seconds, and are measured when opening or refreshing the tab. Unsupported measurements display **Unavailable** rather than zero. SSH size measurements require stream-local forwarding to the Docker daemon socket; a denied measurement leaves the volume inventory visible. No helper containers are created and no volume data is modified.

Volume identity records preserve display attribution through container/history cleanup; they never authorize deletion or Fresh deploy. Unattributable historical anonymous volumes and volumes replaced under the same name are excluded. The read-only endpoint is `GET /applications/{id}/volumes` and requires application read access.

Application deployment/container logs no longer substitute configuration values with `[redacted]`. Terminal formatting is still removed in the viewer. Deployment events use IDs to avoid replay duplicates, and repeated Compose lifecycle progress is normalized without discarding repeated diagnostics. **Clear logs** clears only the container-log viewer's current buffer, resets line numbering and keeps streaming; Docker's retained history is unchanged. Deployment logs do not offer Clear.

## Networks

HAProxy uses `haproxy:3.5-alpine` with `--network=host`. Each application with routes or explicit HTTP readiness checks receives its own managed bridge. Routed services and services with HTTP readiness checks join it; readiness-only services do not receive public routes. Each release/container, including Compose replicas, gets a distinct reserved address before startup. HAProxy uses the verified address and container port, preserving replacement/readiness/switch/drain for eligible Dockerfile applications.

Administrators create or register bridges under **Networks**, then grant them to teams. External bridges remain owned by their original operator; unregistering never deletes them from Docker. Managed networks cannot be deleted while attached, desired by an application, or referenced by retained releases. Failed jobs preserve resources and diagnostics; retrying deletion reruns ownership checks.

Configure additional attachments and per-service hostnames in the application's **Networking** tab. Changes apply on the next deployment. A fixed address must be in the network subnet, outside its dynamic allocation pool, and unused. IPv4 network/broadcast/gateway addresses are unavailable. Registered external networks need a distinct IPAM dynamic range to guarantee fixed reservations. Fixed service addresses require one container and recreate deployment. Compose controls replicas when no single fixed service address is chosen. Rollback restores exact saved settings and fails on conflicts rather than choosing another fixed IP.

In native Linux installations, administrators can use **Networks → Attach Shipyard** to connect the control plane to a ready shared bridge on **Local host**. Attach the application's service to the same network and set its network hostname in **Networking**, then use that hostname and container port in the SOCKS integration. Control-plane attachments apply immediately, are stored in the database and are restored at startup and every 15 seconds, including after system updates. Failed changes retain the requested state and show an error with a retry action; Detach cancels a pending attachment. Remote networks and application/system ingress networks cannot be selected. Shipyard's installation network is protected, and selected networks cannot be deleted or unregistered until Shipyard is detached. Compose installation files do not need editing.

Compose `ports` declarations are removed from effective deployment configuration, leaving saved YAML untouched. A notice identifies affected services in the dashboard and logs. `expose` remains. Host/shared network modes are rejected. Only platform administrators can configure explicit **Published ports** exceptions per application/service. These settings cannot be supplied through ordinary Compose edits or operator resource writes. Published ports require recreate deployment.

Production attachments, fixed addresses and published-port exceptions are not inherited by previews. Preview networks and volumes remain isolated and ephemeral. Persistent production volumes survive project/application deletion.

## TLS policy and proxy upgrades

Every HTTPS, gRPC and TCP TLS-terminating listener requires TLS 1.3 and prefers `X25519MLKEM768`, then `SecP256r1MLKEM768`. Clients without hybrid support can negotiate `X25519`, `P-384` or `P-256`, in that order. TLS 1.2 and earlier are rejected. TLS 1.3 cipher suites are AES-256-GCM, ChaCha20-Poly1305 and AES-128-GCM. Existing RSA/ECDSA certificates still authenticate connections; this change adds hybrid key exchange, not post-quantum certificate signatures.

The official Docker image uses OpenSSL; [OpenSSL 3.5+ supports these hybrid groups](https://docs.openssl.org/3.5/man3/SSL_CTX_set1_curves/). The [HAProxy PQC guide](https://www.haproxy.com/blog/how-to-enable-post-quantum-cryptography-and-tls-termination-with-haproxy) documents the AWS-LC performance packages, but those packages are not needed for this OpenSSL-based image. Shipyard validates the generated configuration using the exact runtime image ID before applying it. Unsupported group names cause validation to fail rather than removing the PQC policy.

TCP passthrough negotiates TLS at the application, so the application's TLS stack controls PQC there. HTTPS and TCP termination forward plaintext over the managed bridge; gRPC uses h2c. This policy protects client-to-HAProxy key exchange and does not add backend TLS.

New servers pull `haproxy:3.5-alpine`. Existing 3.5 containers retain their image ID across configuration reloads. Shipyard refuses to reload older versions and reports that the managed container must be recreated with the new image. Recreate it during a maintenance window, preserving both `/var/lib/shipyard/proxy` mounts, host networking, the restart policy and the `haproxy -W -db -f /usr/local/etc/haproxy/haproxy.cfg` command. Before starting 3.5, remove the obsolete `master-worker` line from the persisted `haproxy.cfg`; HAProxy 3.5 rejects it and the startup command already enables this mode with `-W`. Complete any pending generation recovery on the old proxy before changing images. Container recreation interrupts connections; updating Shipyard alone does not replace an older running proxy. After recreation, apply HAProxy settings or deploy an application to validate and load the new TLS policy.

For live verification, inspect `docker exec shipyard-haproxy haproxy -vv`, then connect with a PQ-aware client forcing `X25519MLKEM768` (for example, OpenSSL 3.5+ `s_client -connect HOST:443 -servername DOMAIN -tls1_3 -groups X25519MLKEM768`). Check that the negotiated group is hybrid. A classical-only TLS 1.3 client should still succeed, while a TLS 1.2-only client should fail.

## SSH and firewall

The SSH identity needs Docker permissions and TCP forwarding to destination container bridge subnets. Configure `AllowTcpForwarding local` (or `yes`) and include managed bridge CIDRs in `PermitOpen` restrictions where applicable; OpenSSH `PermitOpen` accepts explicit destinations, so maintain restrictions as reserved addresses change. Shipyard probes readiness through SSH to container IPs. No public backend ports are needed. Allow public 80/443 and explicitly configured TCP listeners; restrict SSH to trusted control-plane hosts. HAProxy reaches bridges from the host network. Do not expose the Docker socket publicly.

## Explicit reset

This release has no configuration migration or startup reset. Before switching an old installation, back up the control plane and run the old model's `shipyard cleanup-projects --apply` with its installation environment and durable files. This explicitly uses ownership-aware deletion jobs for projects, applications, environments, previews, routes and deployment history, then removes obsolete server preview fields. Stop on reported failures and resolve them before activating this model. Users, teams, servers, integrations, zones, unrelated workloads and persistent application volumes remain. Recreate applications using the new configuration pages.

The reset command never silently deletes rows around a failed host/DNS cleanup. PostgreSQL resources/settings, encrypted releases and reservation records are included in the existing encrypted control-plane backup.
