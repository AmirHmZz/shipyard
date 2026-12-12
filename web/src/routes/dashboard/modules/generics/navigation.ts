import {
  Activity,
  GitBranch,
  Globe2,
  Layers3,
  LayoutDashboard,
  Network,
  Plug,
  Server,
  Settings2,
  Users,
} from "lucide-react";

export const navigation = [
  { group: "Workspace", label: "Overview", path: "/", icon: LayoutDashboard },
  { group: "Workspace", label: "Projects", path: "/projects", icon: Layers3 },
  {
    group: "Workspace",
    label: "Deployments",
    path: "/deployments",
    icon: GitBranch,
  },

  {
    group: "Infrastructure",
    label: "Monitoring",
    path: "/monitoring",
    icon: Activity,
    adminOnly: true,
  },
  { group: "Infrastructure", label: "Servers", path: "/servers", icon: Server },
  {
    group: "Infrastructure",
    label: "Networks",
    path: "/networks",
    icon: Network,
  },
  {
    group: "Infrastructure",
    label: "DNS & domains",
    path: "/dns",
    icon: Globe2,
  },
  {
    group: "Infrastructure",
    label: "Integrations",
    path: "/integrations",
    icon: Plug,
  },
  {
    group: "Administration",
    label: "Teams & access",
    path: "/teams",
    icon: Users,
  },
  {
    group: "Administration",
    label: "Settings",
    path: "/settings",
    icon: Settings2,
  },
];
