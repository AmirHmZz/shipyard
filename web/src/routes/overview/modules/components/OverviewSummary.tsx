import { Box, GitBranch, Layers3, Server } from "lucide-react";

import { OverviewMetricCard } from "./OverviewMetricCard";
export type OverviewSummaryProps = {
  projects: number;
  apps: number;
  servers: number;
  previews: number;
};
export function OverviewSummary({
  projects,
  apps,
  servers,
  previews,
}: OverviewSummaryProps) {
  return (
    <div className="mb-6 grid grid-cols-2 gap-px overflow-hidden rounded-xl border bg-border shadow-xs md:grid-cols-4">
      {[
        {
          title: "Projects",
          count: projects,
          icon: Layers3,
          tone: "bg-primary/10 text-primary",
          path: "/projects",
        },
        {
          title: "Applications",
          count: apps,
          icon: Box,
          tone: "bg-chart-5/10 text-chart-5",
          path: "/projects",
        },
        {
          title: "Servers",
          count: servers,
          icon: Server,
          tone: "bg-chart-2/10 text-chart-2",
          path: "/servers",
        },
        {
          title: "Preview environments",
          count: previews,
          icon: GitBranch,
          tone: "bg-chart-4/10 text-chart-4",
        },
      ].map((s) => (
        <OverviewMetricCard key={s.title} stat={s} />
      ))}
    </div>
  );
}
