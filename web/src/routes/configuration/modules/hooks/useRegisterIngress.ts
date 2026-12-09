import { useApiMutation } from "@/lib/api/use-api-mutation";
import { apiPath } from "@/lib/paths";
import { resourceKeys } from "@/lib/query-keys";
import { resourceResponseSchema } from "@/lib/schemas/resources";

import { configurationKeys } from "../generics";

export function useRegisterIngress(serverId: string) {
  return useApiMutation({
    method: "POST",
    path: apiPath`/servers/${serverId}/ingress-addresses`,
    body: (address: string) => ({ address }),
    schema: resourceResponseSchema,
    invalidate: [configurationKeys.ingress(serverId), resourceKeys.all],
  });
}
