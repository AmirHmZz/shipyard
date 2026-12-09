import { useApiQuery } from "@/lib/api/use-api-query";
import { apiPath } from "@/lib/paths";
import { serverIngressSchema } from "@/lib/schemas/ingress";

import { configurationKeys } from "../generics";

export function useServerIngress(serverId: string) {
  return useApiQuery({
    queryKey: configurationKeys.ingress(serverId),
    path: apiPath`/servers/${serverId}/ingress-addresses`,
    schema: serverIngressSchema,
    refetchInterval: (query) => {
      const state = query.state.data?.migration?.state;
      return state === "queued" || state === "running" ? 3000 : false;
    },
  });
}
