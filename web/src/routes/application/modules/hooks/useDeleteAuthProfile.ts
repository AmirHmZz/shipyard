import * as z from "zod/mini";

import { useApiMutation } from "@/lib/api/use-api-mutation";
import { authProfilesKey } from "@/lib/hooks/useAuthProfiles";
import { apiPath } from "@/lib/paths";

export function useDeleteAuthProfile(appId: string) {
  return useApiMutation({
    method: "DELETE",
    path: (profileId: string) =>
      apiPath`/applications/${appId}/auth-profiles/${profileId}`,
    schema: z.object({ ok: z.boolean() }),
    invalidate: [authProfilesKey(appId)],
    meta: { successMessage: "Auth profile deleted." },
  });
}
