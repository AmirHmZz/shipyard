import { useApiQuery } from "@/lib/api/use-api-query";
import { apiPath } from "@/lib/paths";

import { jobKeys, jobRunsSchema } from "../generics/jobs";
export function useJobRuns(id: string, cursor = "", job = "") {
  return useApiQuery({
    queryKey: jobKeys.runs(id, cursor, job),
    path:
      apiPath`/applications/${id}/runs` +
      "?" +
      new URLSearchParams({ before: cursor, jobId: job }),
    schema: jobRunsSchema,
    refetchInterval: 2000,
  });
}
