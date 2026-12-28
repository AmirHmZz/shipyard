import type { AuthProfileInput } from "@/lib/schemas/route-auth";

import { useApiMutation } from "@/lib/api/use-api-mutation";
import { authProfilesKey } from "@/lib/hooks/useAuthProfiles";
import { apiPath } from "@/lib/paths";
import { authProfileSchema } from "@/lib/schemas/route-auth";

export function useSaveAuthProfile(appId: string, profileId?: string) {
  return useApiMutation({
    method: profileId ? "PUT" : "POST",
    path: profileId
      ? apiPath`/applications/${appId}/auth-profiles/${profileId}`
      : apiPath`/applications/${appId}/auth-profiles`,
    body: (input: AuthProfileInput) => input,
    schema: authProfileSchema,
    invalidate: [authProfilesKey(appId)],
    gcTime: 0,
    meta: { successMessage: "Auth profile saved." },
  });
}
