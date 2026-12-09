# Backup, restore and failed version changes

Use **Settings → System updates** for routine upgrades and downgrades. Every operation creates an encrypted backup and previews migration impacts. See [release operations](releases.md). Avoid replacing native images manually around the updater or removing persistent volumes.

Administrators can also enable maintenance in Settings, wait for running jobs, and export an encrypted backup. Archives include PostgreSQL, durable control-plane files, certificate/account material and the master key. Version-change archives additionally contain the installation .env, Compose and release/installation manifests inside the encrypted payload. Protect the archive and its passphrase separately.

Export enforces the restore limits of 1 GiB per entry and 2 GiB for the uncompressed archive.

Application volumes, release images and remote workspaces are excluded. Preserve /var/lib/shipyard and Docker's application images/volumes separately when needed for application rollback. Restoring the panel cannot recreate missing application data.

## Fresh deploy and deployment history

Use the arrow beside **Deploy** for **Fresh deploy**, **Restart**, **Stop/Start**, or **Delete application**. Fresh deploy requires the exact application name and recreates app-owned named and anonymous volumes after preparing and validating the new release. Shared/external volumes and host bind mounts are preserved. This causes downtime and permanently erases eligible volume data; take application-data backups separately if needed.

If preparation fails, the previous application remains available. Once reset starts, a failed Fresh deploy stays stopped and its traffic is withdrawn. Deploy or roll back explicitly after repairing the failure. Rollback restores images and configuration, never erased data. An interrupted volume removal with an ambiguous acknowledgement requires confirming a new Fresh deploy; the worker will not automatically delete a potentially recreated volume.

In **Deployments**, use **Delete deployment** to remove a completed, inactive deployment, its logs, retained rollback release and unused artifacts. Active deployments, running deployments and pending rollback targets are protected. Cleanup runs durably in the background; use **Retry** if it needs attention. Deleting deployment history preserves application data and the active runtime. **Delete application** remains a separate action and preserves persistent volumes and bind-mounted data.

## Build and release cleanup

Shipyard records build attempts before transferring source. It removes temporary build files after the build and retries cleanup after a disconnect or restart. Failed and cancelled deployments remain in history while Shipyard removes eligible containers, release image tags, and managed files, including artifacts created before the release was saved. Successful deployments retain the ten newest healthy releases and any releases still needed by the active runtime, a queued rollback, or a Job.

Workspaces stay available while a retained release or container bind mount uses them. Shipyard revisits deferred workspaces and preserves modified or unverified files for review. Check deployment events and controller logs for cleanup errors or work blocked by host identity, connectivity, or file ownership. Stale Compose routes and settings are removed after the replacement activates. DNS cleanup can retry independently of deployment readiness.

Remote Debian and Ubuntu hosts use `flock` from `util-linux` to serialize deployment writes and cleanup. Shipyard provisions it on new hosts and includes it in the native executor. Existing remote hosts need that command available before deployment or cleanup.

On the deployment host, `docker system df -v` shows Docker storage usage and `docker buildx du` shows cache usage for the selected builder. Configure BuildKit garbage collection and Docker log rotation on that host. Keep release image tags needed for rollback when reclaiming Docker storage.

## Failed version changes

Root-only operation state and encrypted backups live under /var/lib/shipyard/upgrades/<operation-id>. Preflight failures preserve the installed version. Automatic recovery restores compatible images and only non-destructive reverse migrations. **recovery_required** retains maintenance when this is unsafe. It never runs an unapproved destructive recovery.

Inspect the operation panel, its operation.json journal and protected updater logs. Preserve the journal and archive. Repair host/network faults or restore the pre-change archive with its recorded source release. Do not modify database history/checksums to force startup.

## Restore

Stop the control plane and any active updater. Use an **empty PostgreSQL database**, matching PostgreSQL 18 tools, and the product version recorded in the backup. Supply DATABASE_URL and a writable SHIPYARD_DATA_DIR, then run:

```sh
shipyard restore /secure/path/backup.sybackup
```

Enter the passphrase through stdin and end with EOF, or provide stdin from a secret-management tool. Do not place it in command arguments or logs. An initial restore requires an empty database and imports the backup in one PostgreSQL transaction. It writes restored-master-key under the data directory with mode 0600. Set SHIPYARD_MASTER_KEY from that file before starting. Ensure restored control-plane files are readable by UID 10001.

If restore is interrupted, fix the reported error and rerun with the same archive, database URL, and data directory. Keep the control plane stopped and leave the restore journal and any published files in place so the retry can verify and reuse them.

Version-change archives restore installation files under <data-directory>/installation/. Root must review and restore those files to /opt/shipyard, including the source release's digest-pinned images and original master key. Keep .env mode 0600, install.json mode 0640 root:10001, and the installation directory mode 0750 root:10001. Do not replace source images with a journal's pending target.

Restore deletes saved version-change requests/plans/history and forces maintenance, preventing stale requests from replaying. A host journal alone cannot authorize another operation. Verify Docker identity and ingress attachment before resuming workers. If deliberately restoring to a different Engine, independently inspect its identity on that intended host, then acknowledge it:

```sh
cd /opt/shipyard
docker compose -f compose.host.yaml exec -T shipyard shipyard local-host verify VERIFIED_DAEMON_ID
```

Verify users, fingerprints, application traffic and HTTPS before deliberately disabling maintenance. Missing application images/data still require separate recovery.

## Dashboard HTTPS recovery

Correct the dashboard A/AAAA records and keep public port 80 reachable. Inspect or retry without opening an HTTP dashboard listener:

```sh
cd /opt/shipyard
docker compose -f compose.host.yaml exec -T shipyard shipyard dashboard-access status
docker compose -f compose.host.yaml exec -T shipyard shipyard dashboard-access retry
docker compose -f compose.host.yaml exec -T shipyard shipyard dashboard-access configure panel.example.com
```

Failed hostname changes preserve the previous working HTTPS route. Renewal failures preserve an unexpired certificate. There is no loopback HTTP recovery command.

Application rollback separately restores retained exact images/configuration while preserving volumes. It cannot reverse application database migrations. Missing images, fixed-address conflicts and failed recovery are reported explicitly.

## Deleting a remote server

Administrators use **Servers → Delete server** to review a live inventory, type the exact server name, and acknowledge permanent application-volume deletion. Approval expires after 15 minutes; changed resource revisions or inventory require a fresh review. The native local host and Shipyard system infrastructure cannot be deleted this way.

The durable cleanup removes applications and previews on that server, routes and owned DNS, deployment history, owned containers/volumes/networks, release-image tags, managed release files and the managed HAProxy instance. Projects, environments, connected zones, integrations and applications on other servers remain. Docker Engine/Compose, shared images, external volumes/networks, bind-mounted data and unrelated workloads remain. Unlike server deletion, ordinary project/application deletion continues preserving persistent volumes.

Files added or modified outside Shipyard are preserved, including files inside release directories. Source workspaces record a checksum inventory at transfer time. Older workspaces without this inventory retain source files whose ownership cannot be proven. Cleanup removes only reviewed files with matching checksums, checks for symlink traversal and current bind-mount consumers, and uses only non-recursive removal of empty directories.

An unreachable host, changed Docker identity, ambiguous ownership, DNS failure or unrelated volume/network consumer stops cleanup. The server and remaining records stay visible with the error; no force-forget option exists. Resolve the reported conflict and select **Retry cleanup**. After an SSH failure, **Repair connection** accepts updated host/user/port, verified host fingerprint and write-only credentials, and verifies the same Docker daemon before saving. Blank credentials retain their saved values. Cleanup resumes after a control-plane restart and preserves its completed result and audit trail. Maintenance pauses cleanup workers. System version changes require pending server cleanup to finish, and new cleanup is blocked while a version change is active or needs recovery.

Volume deletion cannot be undone. Control-plane backups do not contain application-volume data; back it up independently before confirming removal.
