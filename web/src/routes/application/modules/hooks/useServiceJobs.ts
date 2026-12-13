import { useApiQuery } from "@/lib/api/use-api-query";
import { apiPath } from "@/lib/paths";

import { jobKeys, serviceJobsSchema } from "../generics/jobs";

export function useServiceJobs(id: string) {
  return useApiQuery({
    queryKey: jobKeys.definitions(id),
    path: apiPath`/applications/${id}/jobs`,
    schema: serviceJobsSchema,
    refetchInterval: 5000,
  });
}
