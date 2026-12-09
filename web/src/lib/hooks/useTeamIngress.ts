import { useApiQuery } from "@/lib/api/use-api-query";
import { apiPath } from "@/lib/paths";
import { teamIngressSchema } from "@/lib/schemas/ingress";

export function useTeamIngress(teamId: string, enabled: boolean) {
  return useApiQuery({
    queryKey: ["team-ingress", teamId],
    path: apiPath`/teams/${teamId}/ingress-addresses`,
    schema: teamIngressSchema,
    enabled: !!teamId && enabled,
  });
}
