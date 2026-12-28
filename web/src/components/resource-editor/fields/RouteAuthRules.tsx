import type { ChangeEvent, MouseEvent } from "react";

import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";
import * as z from "zod/mini";

import { FormField } from "@/components/FormField";
import { InputField } from "@/components/InputField";
import { useResourceForm } from "@/components/resource-forms/controller";
import { Button } from "@/components/ui/button";
import { useAuthProfiles } from "@/lib/hooks/useAuthProfiles";
import {
  authMatchSchema,
  authRuleDraftsSchema,
} from "@/lib/schemas/route-auth";

const ruleId = z.coerce.number().check(z.int(), z.gte(0));
const ruleField = z.enum(["path", "match", "profileId"]);
const ruleAction = z.enum(["up", "down", "remove"]);
const selectClass =
  "h-9 min-w-0 rounded-md border border-input bg-background px-3 text-sm";

export function RouteAuthRules() {
  const {
    state: { data, busy, parent },
    handlers: { update, change },
    derived: { formId },
  } = useResourceForm();
  const https = data.protocol === "https";
  const profiles = useAuthProfiles(parent, https);
  const rows = authRuleDraftsSchema.safeParse(data.authRules).data ?? [];

  function write(next: typeof rows) {
    update("authRules", next);
    change();
  }

  function add() {
    const profileId = profiles.data?.[0]?.id;
    if (!profileId || rows.length >= 16) return;
    write([
      ...rows,
      {
        id: Math.max(-1, ...rows.map((row) => row.id)) + 1,
        match: "exact",
        path: "",
        profileId,
      },
    ]);
  }

  function clear() {
    write([]);
  }

  function edit(event: ChangeEvent<HTMLInputElement | HTMLSelectElement>) {
    const { value, dataset } = event.currentTarget;
    const id = ruleId.safeParse(dataset.ruleId);
    const field = ruleField.safeParse(dataset.field);
    if (!id.success || !field.success) return;
    if (field.data === "match" && !authMatchSchema.safeParse(value).success)
      return;
    write(
      rows.map((row) =>
        row.id === id.data ? { ...row, [field.data]: value } : row,
      ),
    );
  }

  function reorder(event: MouseEvent<HTMLButtonElement>) {
    const id = ruleId.safeParse(event.currentTarget.dataset.ruleId);
    const action = ruleAction.safeParse(event.currentTarget.dataset.action);
    if (!id.success || !action.success) return;
    if (action.data === "remove") {
      write(rows.filter((row) => row.id !== id.data));
      return;
    }
    const index = rows.findIndex((row) => row.id === id.data);
    const target = index + (action.data === "up" ? -1 : 1);
    if (index < 0 || target < 0 || target >= rows.length) return;
    const next = [...rows];
    [next[index], next[target]] = [next[target], next[index]];
    write(next);
  }

  if (!https) {
    return rows.length > 0 ? (
      <Button type="button" variant="outline" disabled={busy} onClick={clear}>
        Remove Basic Auth rules to change protocol
      </Button>
    ) : null;
  }

  return (
    <fieldset
      disabled={busy}
      className="flex min-w-0 flex-col gap-3 border-t pt-4"
    >
      <legend className="text-sm font-medium">HTTP Basic Auth</legend>
      {profiles.isError && (
        <p className="text-xs text-destructive">
          Could not load auth profiles.
        </p>
      )}
      {profiles.isSuccess && profiles.data.length === 0 && (
        <p className="text-xs text-muted-foreground">
          Create an auth profile in the application’s Domains tab.
        </p>
      )}
      {rows.length > 0 && (
        <p className="text-xs text-muted-foreground">
          The first matching rule selects the profile. Matching ignores case, a
          trailing slash, and the query string.
        </p>
      )}
      {rows.map((row, index) => {
        const id = `${formId}-auth-${row.id}`;
        const missing = !profiles.data?.some(
          (profile) => profile.id === row.profileId,
        );
        return (
          <div
            key={row.id}
            className="grid min-w-0 grid-cols-2 gap-3 rounded-lg border p-3"
          >
            <InputField
              className="col-span-2"
              label="Path"
              labelProps={{ htmlFor: `${id}-path` }}
              inputProps={{
                id: `${id}-path`,
                required: true,
                maxLength: 256,
                value: row.path,
                placeholder: row.match === "regex" ? "^/admin(/|$)" : "/admin",
                "data-rule-id": row.id,
                "data-field": "path",
                onChange: edit,
              }}
            />
            <FormField label="Match" labelProps={{ htmlFor: `${id}-match` }}>
              <select
                id={`${id}-match`}
                className={selectClass}
                value={row.match}
                data-rule-id={row.id}
                data-field="match"
                onChange={edit}
              >
                <option value="exact">Exact path</option>
                <option value="subtree">Subtree</option>
                <option value="regex">Regex</option>
              </select>
            </FormField>
            <FormField
              label="Auth profile"
              labelProps={{ htmlFor: `${id}-profile` }}
            >
              <select
                id={`${id}-profile`}
                className={selectClass}
                value={row.profileId}
                data-rule-id={row.id}
                data-field="profileId"
                onChange={edit}
              >
                {missing && (
                  <option value={row.profileId}>Profile unavailable</option>
                )}
                {profiles.data?.map((profile) => (
                  <option key={profile.id} value={profile.id}>
                    {profile.name}
                  </option>
                ))}
              </select>
            </FormField>
            <div className="col-span-2 flex items-center justify-end gap-1">
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`Move auth rule ${index + 1} up`}
                disabled={index === 0}
                data-rule-id={row.id}
                data-action="up"
                onClick={reorder}
              >
                <ArrowUp />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`Move auth rule ${index + 1} down`}
                disabled={index === rows.length - 1}
                data-rule-id={row.id}
                data-action="down"
                onClick={reorder}
              >
                <ArrowDown />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`Remove auth rule ${index + 1}`}
                data-rule-id={row.id}
                data-action="remove"
                onClick={reorder}
              >
                <Trash2 />
              </Button>
            </div>
          </div>
        );
      })}
      <Button
        type="button"
        variant="outline"
        className="self-start"
        disabled={!profiles.data?.length || rows.length >= 16}
        onClick={add}
      >
        <Plus /> Add auth rule
      </Button>
    </fieldset>
  );
}
