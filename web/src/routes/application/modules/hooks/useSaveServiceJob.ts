import { useApiMutation } from "@/lib/api/use-api-mutation";
import { apiPath } from "@/lib/paths";

import type { ServiceJob } from "../generics/jobs";

import { jobKeys, serviceJobSchema } from "../generics/jobs";

export function useSaveServiceJob(id: string) {
  return useApiMutation({
    method: "PUT",
    path: apiPath`/applications/${id}/jobs`,
    schema: serviceJobSchema,
    body: (job: ServiceJob) => job,
    invalidate: [jobKeys.all(id)],
    meta: { successMessage: "Job saved" },
  });
}
