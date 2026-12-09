import { IngressAddressField } from "@/components/IngressAddressField";
import { useResourceForm } from "@/components/resource-forms/controller";
import { fields } from "@/lib/resource-form-definitions";
import { previewRoutingDraftSchema } from "@/lib/schemas/application";
import { useAdmin } from "@/lib/session";

import type { ResourceFieldProps } from "../types";

import { COMPOSE_HIDDEN_FIELDS } from "../constants";
import { ResourceField } from "../fields/ResourceField";

export type ResourceSchemaFieldsProps = Omit<ResourceFieldProps, "f">;
export function ResourceSchemaFields({
  kind,
  resources,
  existing,
  services,
  repos,
  branches,
}: ResourceSchemaFieldsProps) {
  const {
    state: { data, project },
    handlers: { update },
  } = useResourceForm();
  const admin = useAdmin();
  const messenger = data.provider === "telegram" || data.provider === "bale";
  const preview = previewRoutingDraftSchema.safeParse(data.previewRouting);
  const privatePreview = preview.success && preview.data.mode === "private";
  const team =
    existing?.teamId ??
    resources.find((item) => item.id === project)?.teamId ??
    "";
  function changePreviewIngress(value: string) {
    update("previewIngressAddressId", value);
  }
  return (
    <>
      {(fields[kind] || [])
        .filter(
          (f) =>
            !(
              (f.key === "proxyId" ||
                (kind === "webhook" && f.key === "provider")) &&
              !admin
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "webhook" &&
              (messenger
                ? ["url", "signing_secret"].includes(f.key)
                : ["chatId", "token"].includes(f.key))
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "application" &&
              ((f.key === "composeMode" && data.engine !== "compose") ||
                (f.key === "file" &&
                  data.engine === "compose" &&
                  data.composeMode === "inline") ||
                (f.key === "workload" && !!existing) ||
                (f.key === "jobService" &&
                  (data.workload !== "job" || data.engine !== "compose")) ||
                (data.workload === "job" &&
                  [
                    "worker",
                    "readinessMode",
                    "readinessChecks",
                    "healthTimeout",
                    "previews",
                    "previewRouting",
                    "previewDomain",
                    "previewZoneId",
                  ].includes(f.key)))
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "application" &&
              f.key === "readinessChecks" &&
              data.readinessMode === "container"
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "server" &&
              data.connection === "local" &&
              [
                "host",
                "port",
                "user",
                "fingerprint",
                "authMethod",
                "private_key",
                "password",
              ].includes(f.key)
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "application" &&
              ["previewDomain", "previewZoneId", "previewRouting"].includes(
                f.key,
              ) &&
              !data.previews
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "application" &&
              ["previewDomain", "previewZoneId"].includes(f.key) &&
              privatePreview
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "application" &&
              data.source === "compose" &&
              COMPOSE_HIDDEN_FIELDS.has(f.key)
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "server" &&
              ((f.key === "private_key" && data.authMethod === "password") ||
                (f.key === "password" && data.authMethod !== "password"))
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "git" &&
              (data.provider === "github"
                ? ["url", "token"].includes(f.key)
                : ["appId", "installationId", "private_key"].includes(f.key))
            ),
        )
        .filter(
          (f) =>
            !(
              kind === "route" &&
              (data.protocol === "tcp"
                ? false
                : ["listenPort", "tls"].includes(f.key))
            ),
        )
        .map((f) => (
          <ResourceField
            key={f.key}
            kind={kind}
            resources={resources}
            existing={existing}
            services={services}
            repos={repos}
            branches={branches}
            f={f}
          />
        ))}
      {kind === "application" &&
        data.previews &&
        !privatePreview &&
        data.workload !== "job" &&
        data.source !== "compose" && (
          <IngressAddressField
            teamId={team}
            serverId={String(data.serverId || "")}
            value={String(data.previewIngressAddressId || "")}
            label="Preview ingress IP"
            onValueChange={changePreviewIngress}
          />
        )}
    </>
  );
}
