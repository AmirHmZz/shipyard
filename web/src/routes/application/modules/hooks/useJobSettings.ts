import { useApiQuery } from "@/lib/api/use-api-query";
import { apiPath } from "@/lib/paths";

import { jobKeys, jobSettingsSchema } from "../generics/jobs";
export function useJobSettings(id: string, job = "") {
  return useApiQuery({
    queryKey: jobKeys.settings(id, job),
    path:
      apiPath`/applications/${id}/job-settings` +
      "?" +
      new URLSearchParams({ jobId: job }),
    schema: jobSettingsSchema,
    refetchInterval: 5000,
  });
}
