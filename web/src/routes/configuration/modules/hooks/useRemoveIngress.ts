import { useApiMutation } from "@/lib/api/use-api-mutation";
import { apiPath } from "@/lib/paths";
import { resourceKeys } from "@/lib/query-keys";
import { okResponseSchema } from "@/lib/schemas/acknowledgements";

import { configurationKeys } from "../generics";

export function useRemoveIngress(serverId: string) {
  return useApiMutation({
    method: "DELETE",
    path: (id: string) => apiPath`/resources/${id}`,
    schema: okResponseSchema,
    invalidate: [
      configurationKeys.ingress(serverId),
      resourceKeys.all,
      ["team-ingress"],
    ],
  });
}
