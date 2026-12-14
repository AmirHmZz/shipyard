import {
  FileCode2,
  HardDrive,
  GitBranch,
  Globe2,
  History,
  LayoutDashboard,
  Network,
  SlidersHorizontal,
  ScrollText,
  Terminal,
  Clock,
  ListChecks,
} from "lucide-react";

import type { SectionTabsProps } from "@/components/SectionTabs";
import type { Resource } from "@/lib/api/types";

import { SectionTabs } from "@/components/SectionTabs";
import { usesInlineCompose } from "@/lib/compose-source";
import { loadComposeEditor } from "@/lib/feature-loaders";

function preloadCompose() {
  void loadComposeEditor().catch(() => {});
}

export type ApplicationTabsProps = Pick<
  SectionTabsProps,
  "value" | "onValueChange" | "children"
> & {
  app: Resource;
  directCompose: boolean;
};
export function ApplicationTabs({
  app,
  directCompose,
  ...props
}: ApplicationTabsProps) {
  const job = app.data.workload === "job";
  const preview = Boolean(app.data.previewOf);
  const tabs = [
    { value: "overview", icon: LayoutDashboard },
    ...(usesInlineCompose(app.data) && app.canWrite
      ? [{ value: "compose", icon: FileCode2, preload: preloadCompose }]
      : []),
    { value: "deployments", icon: History },
    ...(job
      ? [
          { value: "runs", icon: ListChecks },
          { value: "schedule", icon: Clock },
        ]
      : [{ value: "domains", icon: Globe2 }]),
    ...(!job && !preview ? [{ value: "jobs", icon: ListChecks }] : []),
    { value: "resources", icon: SlidersHorizontal },
    ...(!job && !preview ? [{ value: "automation", icon: Clock }] : []),
    { value: "variables", icon: SlidersHorizontal },
    { value: "networking", icon: Network },
    { value: "volumes", icon: HardDrive },
    ...(!directCompose && !preview && !job
      ? [{ value: "previews", icon: GitBranch }]
      : []),
    ...(job
      ? []
      : [
          { value: "logs", icon: ScrollText },
          { value: "terminal", icon: Terminal, disabled: !app.canWrite },
        ]),
  ];
  return (
    <SectionTabs label="Application sections" sticky tabs={tabs} {...props} />
  );
}
