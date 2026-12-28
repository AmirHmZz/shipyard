import { useApiQuery } from "@/lib/api/use-api-query";
import { apiPath } from "@/lib/paths";
import { authProfileListSchema } from "@/lib/schemas/route-auth";

export function authProfilesKey(appId: string) {
  return ["auth-profiles", appId];
}

export function useAuthProfiles(appId: string, enabled: boolean, poll = false) {
  return useApiQuery({
    queryKey: authProfilesKey(appId),
    path: apiPath`/applications/${appId}/auth-profiles`,
    schema: authProfileListSchema,
    enabled: enabled && !!appId,
    refetchInterval: poll ? 5000 : false,
  });
}
