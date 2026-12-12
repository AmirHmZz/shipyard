import { ArrowRight, GitBranch, Plus } from "lucide-react";
import { Link } from "react-router";

import { FlushCard } from "@/components/FlushCard";
import { ResourceEditor } from "@/components/resource-editor";
import { Empty, ErrorState, Loading, PageHeader } from "@/components/Shared";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

import { useOverviewPage } from "../hooks";
import { OverviewGettingStarted } from "./OverviewGettingStarted";
import { OverviewProjectCard } from "./OverviewProjectCard";
import { OverviewSummary } from "./OverviewSummary";
import { RecentDeploymentContent } from "./RecentDeploymentContent";
export function OverviewMainView() {
  const { state, derived, handlers } = useOverviewPage();
  const { editor } = state;
  const {
    resources,
    deployments,
    index,
    rows,
    projects,
    apps,
    servers,
    previews,
  } = derived;
  const { openEditor, createProject, handleEditorOpenChange } = handlers;
  if (resources.isPending) return <Loading />;
  if (resources.error) return <ErrorState error={resources.error} />;
  return (
    <>
      <PageHeader title="A clear view of what’s shipping.">
        <Button
          disabled={!rows.some((r) => r.kind === "team" && r.canWrite)}
          onClick={createProject}
        >
          <Plus />
          New project
        </Button>
      </PageHeader>
      <OverviewSummary
        projects={projects.length}
        apps={apps.length}
        servers={servers.length}
        previews={previews.length}
      />
      {!apps.length && (
        <OverviewGettingStarted rows={rows} openEditor={openEditor} />
      )}
      <div className="mb-3 flex items-center justify-between">
        <h2 className="flex items-center gap-2 font-semibold tracking-tight">
          Your projects
          <Badge variant="secondary" className="tabular-nums">
            {projects.length}
          </Badge>
        </h2>
        <Button variant="ghost" size="sm" asChild>
          <Link to="/projects">
            View all
            <ArrowRight className="size-3" />
          </Link>
        </Button>
      </div>
      {projects.length ? (
        <div className="mb-6 grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {projects.slice(0, 6).map((p) => (
            <OverviewProjectCard key={p.id} project={p} index={index} />
          ))}
        </div>
      ) : (
        <div className="mb-6">
          <Empty
            title="Room for your next idea"
            description="Projects keep your applications, environments, and team access together."
            action={
              <Button variant="outline" size="sm" onClick={createProject}>
                <Plus />
                Create project
              </Button>
            }
          />
        </div>
      )}
      <FlushCard>
        <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3 sm:px-5">
          <h2 className="flex items-center gap-2 font-semibold tracking-tight">
            <GitBranch className="size-4 text-primary" aria-hidden="true" />
            Recent deployments
          </h2>
          <Button variant="ghost" size="sm" asChild>
            <Link to="/deployments">
              Deployment history
              <ArrowRight />
            </Link>
          </Button>
        </div>
        <RecentDeploymentContent deployments={deployments} rows={rows} />
      </FlushCard>
      <ResourceEditor
        open={!!editor}
        onOpenChange={handleEditorOpenChange}
        kind={editor}
        resources={rows}
      />
    </>
  );
}
