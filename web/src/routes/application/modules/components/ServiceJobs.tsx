import type { ChangeEvent } from "react";

import { ListChecks, Pencil, Plus } from "lucide-react";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { Resource } from "@/lib/api/types";

import { SettingsHeading } from "@/components/SettingsHeading";
import { Empty, ErrorState, Loading } from "@/components/Shared";
import { Button } from "@/components/ui/button";

import type { ServiceJob } from "../generics/jobs";

import { useServiceJobs } from "../hooks/useServiceJobs";
import { JobRuns } from "./JobRuns";
import { JobSchedule } from "./JobSchedule";
import { ServiceJobForm } from "./ServiceJobForm";

export type ServiceJobsProps = { app: Resource; prepared: boolean };
export function ServiceJobs({ app, prepared }: ServiceJobsProps) {
  const definitions = useServiceJobs(app.id);
  const [params, setParams] = useSearchParams();
  const [form, setForm] = useState<"create" | "edit" | null>(null);
  const jobs = definitions.data?.items || [];
  const active = jobs.find((job) => job.id === params.get("job")) ?? jobs[0];

  function select(job: string) {
    const next = new URLSearchParams(params);
    next.set("job", job);
    next.delete("run");
    setParams(next, { replace: true, preventScrollReset: true });
  }
  function changeJob(event: ChangeEvent<HTMLSelectElement>) {
    select(event.currentTarget.value);
    setForm(null);
  }
  function create() {
    setForm("create");
  }
  function edit() {
    setForm("edit");
  }
  function close() {
    setForm(null);
  }
  function saved(job: ServiceJob) {
    select(job.id);
    close();
  }

  if (definitions.isPending) return <Loading />;
  if (definitions.error) return <ErrorState error={definitions.error} />;
  const services = definitions.data.services;
  return (
    <div className="flex min-w-0 flex-col gap-6">
      <SettingsHeading
        title="Jobs"
        description="Run commands using this application’s deployed images."
        action={
          app.canWrite && (
            <Button onClick={create}>
              <Plus /> New job
            </Button>
          )
        }
      />
      {active && (
        <div className="flex flex-wrap items-end gap-3">
          <label className="flex flex-col gap-2 text-sm font-medium">
            Job
            <select
              value={active.id}
              onChange={changeJob}
              className="h-9 min-w-48 rounded-md border bg-background px-3"
            >
              {jobs.map((job) => (
                <option key={job.id} value={job.id}>
                  {job.name}
                </option>
              ))}
            </select>
          </label>
          {app.canWrite && form === null && (
            <Button variant="outline" onClick={edit}>
              <Pencil /> Edit job
            </Button>
          )}
        </div>
      )}
      {form && app.canWrite && (
        <ServiceJobForm
          key={form === "create" ? "new" : active?.id}
          appId={app.id}
          job={form === "edit" ? active : undefined}
          services={services}
          onSaved={saved}
          onCancel={close}
        />
      )}
      {!active && !form && (
        <Empty
          title="No jobs configured"
          description="Jobs can run commands on demand or on a schedule."
          icon={<ListChecks />}
        />
      )}
      {active && !form && (
        <>
          <JobRuns
            key={active.id}
            app={app}
            job={active.id}
            prepared={prepared}
          />
          <JobSchedule key={active.id} app={app} job={active.id} />
        </>
      )}
    </div>
  );
}
