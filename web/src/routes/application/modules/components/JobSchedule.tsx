import type { Resource } from "@/lib/api/types";

import { ErrorState, Loading } from "@/components/Shared";

import { useJobSettings } from "../hooks/useJobSettings";
import { JobScheduleForm } from "./JobScheduleForm";
export type JobScheduleProps = { app: Resource; job?: string };
export function JobSchedule({ app, job }: JobScheduleProps) {
  const settings = useJobSettings(app.id, job);
  if (settings.isPending) return <Loading />;
  if (!settings.data)
    return settings.error ? <ErrorState error={settings.error} /> : null;
  return (
    <JobScheduleForm key={app.id} app={app} initial={settings.data} job={job} />
  );
}
