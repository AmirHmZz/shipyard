import { useApiQuery } from "@/lib/api/use-api-query";
import { apiPath } from "@/lib/paths";

import { jobKeys, jobSettingsSchema } from "../generics/jobs";
export function usePreviewJobSchedule(
  id: string,
  cron: string,
  timezone: string,
  job = "",
) {
  return useApiQuery({
    queryKey: jobKeys.preview(id, cron, timezone, job),
    path:
      apiPath`/applications/${id}/job-settings` +
      "?" +
      new URLSearchParams({ cron, timezone, jobId: job }),
    schema: jobSettingsSchema,
    enabled: !!cron && !!timezone,
    retry: false,
  });
}
