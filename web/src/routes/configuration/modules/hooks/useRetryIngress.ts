import { useApiMutation } from "@/lib/api/use-api-mutation";
import { apiPath } from "@/lib/paths";
import { okResponseSchema } from "@/lib/schemas/acknowledgements";

import { configurationKeys } from "../generics";

export function useRetryIngress(serverId: string) {
  return useApiMutation({
    method: "POST",
    path: apiPath`/servers/${serverId}/ingress-addresses/retry`,
    schema: okResponseSchema,
    invalidate: [configurationKeys.ingress(serverId)],
  });
}
