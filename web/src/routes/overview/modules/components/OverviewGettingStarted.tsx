import type { MouseEvent } from "react";

import type { Resource } from "@/lib/api/types";

import { Card, CardContent } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";

import { OverviewGettingStartedStep } from "./OverviewGettingStartedStep";

export type OverviewGettingStartedProps = {
  rows: Resource[];
  openEditor: (kind: string) => void;
};
export function OverviewGettingStarted({
  rows,
  openEditor,
}: OverviewGettingStartedProps) {
  const steps = [
    {
      kind: "team",
      label: "Create a team",
      detail: "Manage project access.",
    },
    {
      kind: "server",
      label: "Connect a server",
      detail: "Add a Docker host over SSH.",
    },
    {
      kind: "git",
      label: "Connect your repository",
      detail: "Link GitHub or Gitea.",
    },
    {
      kind: "project",
      label: "Create your first project",
      detail: "Organize apps and environments.",
    },
  ];
  const progress = steps.map((step, index) => ({
    ...step,
    done: rows.some((resource) => resource.kind === step.kind),
    number: index + 1,
  }));
  const completed = progress.filter((step) => step.done).length;
  function handleStepClick(event: MouseEvent<HTMLDivElement>) {
    if (!(event.target instanceof Element)) return;
    const button = event.target.closest<HTMLButtonElement>(
      "button[data-overview-kind]",
    );
    if (!button || button.disabled || !event.currentTarget.contains(button))
      return;
    if (button.dataset.overviewKind) openEditor(button.dataset.overviewKind);
  }
  return (
    <Card className="mb-6 py-0">
      <CardContent className="grid items-center gap-5 p-5 xl:grid-cols-[1fr_2fr] xl:gap-8">
        <div className="flex flex-col gap-2">
          <h2 className="text-lg font-semibold tracking-tight">
            Set up your workspace
          </h2>
          <p className="text-sm leading-relaxed text-muted-foreground">
            Connect a server and repository, then create a project for your
            first deployment.
          </p>
          <div className="mt-2 flex items-center gap-3">
            <Progress
              aria-label="Workspace setup"
              className="h-1.5 bg-muted"
              value={(100 * completed) / progress.length}
            />
            <span className="shrink-0 text-xs font-medium text-primary">
              {completed} of {progress.length} complete
            </span>
          </div>
        </div>
        <div className="grid gap-3 sm:grid-cols-2" onClick={handleStepClick}>
          {progress.map((step) => (
            <OverviewGettingStartedStep key={step.kind} step={step} />
          ))}
        </div>
      </CardContent>
    </Card>
  );
}
