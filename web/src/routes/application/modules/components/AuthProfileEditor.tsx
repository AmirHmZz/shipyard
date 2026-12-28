import type { ChangeEvent, FormEvent, MouseEvent } from "react";

import { Plus, Trash2 } from "lucide-react";
import { useId, useState } from "react";
import * as z from "zod/mini";

import type { AuthProfile } from "@/lib/schemas/route-auth";

import { InputField } from "@/components/InputField";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { toastValidationError } from "@/lib/api/toaster";
import { authProfileInputSchema } from "@/lib/schemas/route-auth";

import { useSaveAuthProfile } from "../hooks/useSaveAuthProfile";

const userId = z.coerce.number().check(z.int(), z.gte(0));
const userField = z.enum(["username", "password"]);

export type AuthProfileEditorProps = {
  appId: string;
  profile?: AuthProfile;
  onClose: () => void;
};

export function AuthProfileEditor({
  appId,
  profile,
  onClose,
}: AuthProfileEditorProps) {
  const formId = useId();
  const [name, setName] = useState(profile?.name ?? "");
  const [users, setUsers] = useState(() =>
    (profile?.usernames ?? [""]).map((username, id) => ({
      id,
      username,
      password: "",
    })),
  );
  const save = useSaveAuthProfile(appId, profile?.id);

  function editName(event: ChangeEvent<HTMLInputElement>) {
    setName(event.currentTarget.value);
  }

  function editUser(event: ChangeEvent<HTMLInputElement>) {
    const { value, dataset } = event.currentTarget;
    const id = userId.safeParse(dataset.userId);
    const field = userField.safeParse(dataset.field);
    if (!id.success || !field.success) return;
    setUsers((current) =>
      current.map((user) =>
        user.id === id.data ? { ...user, [field.data]: value } : user,
      ),
    );
  }

  function addUser() {
    setUsers((current) => [
      ...current,
      {
        id: Math.max(-1, ...current.map((user) => user.id)) + 1,
        username: "",
        password: "",
      },
    ]);
  }

  function removeUser(event: MouseEvent<HTMLButtonElement>) {
    const id = userId.safeParse(event.currentTarget.dataset.userId);
    if (!id.success) return;
    setUsers((current) => current.filter((user) => user.id !== id.data));
  }

  function openChange(open: boolean) {
    if (!open && !save.isPending) onClose();
  }

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const result = authProfileInputSchema.safeParse({
      name,
      users,
      version: profile?.version ?? 0,
    });
    if (!result.success) {
      toastValidationError(result.error);
      return;
    }
    save.mutate(result.data, { onSuccess: onClose });
  }

  return (
    <Dialog open onOpenChange={openChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>
            {profile ? "Edit auth profile" : "Add auth profile"}
          </DialogTitle>
          <DialogDescription>
            Users in this profile can access every path that uses it.
          </DialogDescription>
        </DialogHeader>
        <form className="flex flex-col gap-4" onSubmit={onSubmit}>
          <fieldset disabled={save.isPending} className="flex flex-col gap-3">
            <InputField
              label="Profile name"
              labelProps={{ htmlFor: `${formId}-name` }}
              inputProps={{
                id: `${formId}-name`,
                value: name,
                required: true,
                maxLength: 120,
                onChange: editName,
              }}
            />
            {users.map((user) => {
              const id = `${formId}-${user.id}`;
              const existing = profile?.usernames.includes(user.username);
              return (
                <div key={user.id} className="flex flex-wrap items-end gap-2">
                  <InputField
                    className="min-w-32 flex-1"
                    label="Username"
                    labelProps={{ htmlFor: `${id}-username` }}
                    inputProps={{
                      id: `${id}-username`,
                      required: true,
                      maxLength: 64,
                      autoComplete: "off",
                      "data-user-id": user.id,
                      "data-field": "username",
                      value: user.username,
                      onChange: editUser,
                    }}
                  />
                  <InputField
                    className="min-w-40 flex-1"
                    label="Password"
                    labelProps={{ htmlFor: `${id}-password` }}
                    inputProps={{
                      id: `${id}-password`,
                      required: !existing,
                      type: "password",
                      autoComplete: "new-password",
                      "data-user-id": user.id,
                      "data-field": "password",
                      value: user.password,
                      placeholder: existing ? "Leave blank to keep" : undefined,
                      onChange: editUser,
                    }}
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label="Remove user"
                    disabled={users.length === 1}
                    data-user-id={user.id}
                    onClick={removeUser}
                  >
                    <Trash2 />
                  </Button>
                </div>
              );
            })}
            <Button
              type="button"
              className="self-start"
              variant="outline"
              disabled={users.length >= 16}
              onClick={addUser}
            >
              <Plus /> Add user
            </Button>
          </fieldset>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={save.isPending}
              onClick={onClose}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? "Saving…" : "Save profile"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
