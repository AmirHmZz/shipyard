import type { MouseEvent } from "react";

import { KeyRound, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";

import type { Resource } from "@/lib/api/types";
import type { AuthProfile } from "@/lib/schemas/route-auth";

import { SettingsHeading } from "@/components/SettingsHeading";
import { Confirm, ErrorState } from "@/components/Shared";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useAuthProfiles } from "@/lib/hooks/useAuthProfiles";
import { routeAuthRulesSchema } from "@/lib/schemas/route-auth";

import { useDeleteAuthProfile } from "../hooks/useDeleteAuthProfile";
import { AuthProfileEditor } from "./AuthProfileEditor";

export type ApplicationAuthProfilesProps = {
  app: Resource;
  routes: Resource[];
};

export function ApplicationAuthProfiles({
  app,
  routes,
}: ApplicationAuthProfilesProps) {
  const profiles = useAuthProfiles(app.id, true, true);
  const deletion = useDeleteAuthProfile(app.id);
  const [editor, setEditor] = useState<AuthProfile | "new" | null>(null);
  const [removing, setRemoving] = useState<AuthProfile | null>(null);
  const references = new Map<string, Set<string>>();
  for (const route of routes) {
    const rules =
      routeAuthRulesSchema.safeParse(route.data.authRules).data ?? [];
    for (const rule of rules) {
      const domains = references.get(rule.profileId) ?? new Set<string>();
      domains.add(route.name);
      references.set(rule.profileId, domains);
    }
  }

  function add() {
    setEditor("new");
  }

  function closeEditor() {
    setEditor(null);
  }

  function profileAction(event: MouseEvent<HTMLButtonElement>) {
    const { profileId, action } = event.currentTarget.dataset;
    const profile = profiles.data?.find((item) => item.id === profileId);
    if (!profile) return;
    if (action === "edit") setEditor(profile);
    if (action === "delete") setRemoving(profile);
  }

  function closeDelete(open: boolean) {
    if (!open && !deletion.isPending) setRemoving(null);
  }

  function deleteProfile() {
    if (removing)
      deletion.mutate(removing.id, { onSuccess: () => setRemoving(null) });
  }

  return (
    <section className="flex flex-col gap-4 border-t pt-6">
      <SettingsHeading
        title="Auth profiles"
        description="Manage credentials for Basic Auth rules on this application’s domains."
        action={
          app.canWrite && (
            <Button variant="outline" onClick={add}>
              <Plus /> Add auth profile
            </Button>
          )
        }
      />
      {profiles.error && <ErrorState error={profiles.error} />}
      {profiles.data?.length === 0 && (
        <p className="text-sm text-muted-foreground">No auth profiles.</p>
      )}
      {profiles.data?.map((profile) => {
        const domains = [...(references.get(profile.id) ?? [])];
        const inUse = domains.length > 0 || profile.appliedVersion > 0;
        const pending =
          inUse &&
          (domains.length === 0 || profile.appliedVersion !== profile.version);
        return (
          <div
            key={profile.id}
            className="flex flex-wrap items-start gap-3 rounded-lg border p-4"
          >
            <KeyRound
              className="mt-0.5 size-4 text-muted-foreground"
              aria-hidden
            />
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="break-all text-sm font-medium">
                  {profile.name}
                </h3>
                {pending && (
                  <Badge variant="secondary">Waiting for proxy sync</Badge>
                )}
              </div>
              <p className="break-all text-sm text-muted-foreground">
                {profile.usernames.join(", ")}
              </p>
              {domains.length > 0 && (
                <p className="break-all text-xs text-muted-foreground">
                  {domains.join(", ")}
                </p>
              )}
            </div>
            {app.canWrite && (
              <div className="flex gap-1">
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Edit ${profile.name}`}
                  data-profile-id={profile.id}
                  data-action="edit"
                  onClick={profileAction}
                >
                  <Pencil />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Delete ${profile.name}`}
                  title={
                    inUse
                      ? "Remove the profile from its routes and wait for proxy sync"
                      : undefined
                  }
                  disabled={inUse}
                  data-profile-id={profile.id}
                  data-action="delete"
                  onClick={profileAction}
                >
                  <Trash2 />
                </Button>
              </div>
            )}
          </div>
        );
      })}
      {editor && (
        <AuthProfileEditor
          appId={app.id}
          profile={editor === "new" ? undefined : editor}
          onClose={closeEditor}
        />
      )}
      {removing && (
        <Confirm
          open
          onOpenChange={closeDelete}
          title={`Delete ${removing.name}?`}
          description="This removes the profile and all its credentials."
          onConfirm={deleteProfile}
          pending={deletion.isPending}
          destructive
        />
      )}
    </section>
  );
}
