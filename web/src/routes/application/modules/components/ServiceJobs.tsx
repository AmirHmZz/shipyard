import type { MouseEvent } from "react";

import { ArrowLeft, ListChecks, Plus } from "lucide-react";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { Resource } from "@/lib/api/types";

import { FlushCard } from "@/components/FlushCard";
import { SettingsHeading } from "@/components/SettingsHeading";
import { Empty, ErrorState, Loading, StateBadge } from "@/components/Shared";
import { Button } from "@/components/ui/button";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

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
  const selectedJob = params.get("job");
  const active =
    jobs.find((job) => job.id === selectedJob) ??
    (!selectedJob && params.has("run") ? jobs[0] : undefined);

  function select(job: string) {
    const next = new URLSearchParams(params);
    if (job) next.set("job", job);
    else next.delete("job");
    next.delete("run");
    setParams(next, { replace: true });
  }
  function openJob(event: MouseEvent<HTMLButtonElement>) {
    select(event.currentTarget.dataset.job || "");
    setForm(null);
  }
  function backToJobs() {
    select("");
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
  const defaultService = services.length === 1 ? services[0] : "Default";
  const editor = form && app.canWrite && (
    <ServiceJobForm
      key={form === "create" ? "new" : active?.id}
      appId={app.id}
      job={form === "edit" ? active : undefined}
      services={services}
      onSaved={saved}
      onCancel={close}
    />
  );
  return (
    <div className="flex min-w-0 flex-col gap-6">
      {active ? (
        <Button
          variant="ghost"
          size="sm"
          className="self-start"
          onClick={backToJobs}
        >
          <ArrowLeft /> All jobs
        </Button>
      ) : (
        <SettingsHeading
          title="Jobs"
          action={
            app.canWrite && (
              <Button onClick={create} disabled={form === "create"}>
                <Plus /> New job
              </Button>
            )
          }
        />
      )}
      {!active && editor}
      {!active && !jobs.length && !form && (
        <Empty
          title="No jobs configured"
          description="Jobs can run commands on demand or on a schedule."
          icon={<ListChecks />}
        />
      )}
      {!active && jobs.length > 0 && (
        <FlushCard>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="pl-4">Job</TableHead>
                <TableHead>Source service</TableHead>
                <TableHead>Schedule</TableHead>
                <TableHead className="pr-4">Latest run</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {jobs.map((job) => (
                <TableRow key={job.id}>
                  <TableCell className="pl-4">
                    <Button
                      variant="link"
                      size="sm"
                      className="h-auto p-0 text-left whitespace-normal"
                      data-job={job.id}
                      onClick={openJob}
                    >
                      {job.name}
                    </Button>
                  </TableCell>
                  <TableCell>{job.service || defaultService}</TableCell>
                  <TableCell>
                    {job.enabled ? (
                      <div className="flex flex-col">
                        <code>{job.cron}</code>
                        <span className="text-xs text-muted-foreground">
                          {job.timezone}
                        </span>
                      </div>
                    ) : (
                      "Manual"
                    )}
                  </TableCell>
                  <TableCell className="pr-4">
                    {job.lastRunState ? (
                      <StateBadge state={job.lastRunState} />
                    ) : (
                      "No runs"
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </FlushCard>
      )}
      {active && (
        <>
          <JobRuns
            key={active.id}
            app={app}
            job={active.id}
            prepared={prepared}
            name={active.name}
            onEdit={app.canWrite && !form ? edit : undefined}
          >
            {editor}
          </JobRuns>
          <JobSchedule key={active.id} app={app} job={active.id} />
        </>
      )}
    </div>
  );
}
