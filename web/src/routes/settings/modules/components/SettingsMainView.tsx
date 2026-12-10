import {
  Bell,
  BadgeCheck,
  Download,
  History as HistoryIcon,
  ListTodo,
  LockKeyhole,
  Plug,
  RefreshCw,
  ShieldCheck,
  Users,
} from "lucide-react";
import { useSyncExternalStore } from "react";
import { Navigate, useSearchParams } from "react-router";

import type { Session } from "@/lib/api/types";

import { PageHeader } from "@/components/Shared";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

import { Backup } from "./Backup";
import { CertificateNetwork } from "./CertificateNetwork";
import { DashboardAccess } from "./DashboardAccess";
import { History } from "./History";
import { McpAccess } from "./McpAccess";
import { PasswordSettings } from "./PasswordSettings";
import { Security } from "./Security";
import { SystemUpdates } from "./SystemUpdates";
import { UserSettings } from "./UserSettings";

const settingsTabs = [
  { value: "security", label: "Account security", icon: ShieldCheck },
  { value: "mcp", label: "MCP access", icon: Plug },
  { value: "updates", label: "System updates", icon: RefreshCw, admin: true },
  {
    value: "dashboard",
    label: "Dashboard access",
    icon: LockKeyhole,
    admin: true,
  },
  {
    value: "certificates",
    label: "Certificates",
    icon: BadgeCheck,
    admin: true,
  },
  { value: "backup", label: "Backup & recovery", icon: Download, admin: true },
  { value: "jobs", label: "Jobs", icon: ListTodo, admin: true },
  { value: "alerts", label: "Alerts", icon: Bell, admin: true },
  { value: "users", label: "Users", icon: Users, admin: true },
  { value: "audit", label: "Audit log", icon: HistoryIcon },
];

const sideNavigationQuery = "(min-width: 64rem)";

function subscribeToSideNavigation(onChange: () => void) {
  const query = window.matchMedia(sideNavigationQuery);
  query.addEventListener("change", onChange);
  return () => query.removeEventListener("change", onChange);
}

function hasSideNavigation() {
  return window.matchMedia(sideNavigationQuery).matches;
}

function getServerSideNavigation() {
  return false;
}

export type SettingsMainViewProps = { session: Session };
export function SettingsMainView({ session }: SettingsMainViewProps) {
  const [params, setParams] = useSearchParams();
  const sideNavigation = useSyncExternalStore(
    subscribeToSideNavigation,
    hasSideNavigation,
    getServerSideNavigation,
  );
  const tabs = settingsTabs.filter((tab) => !tab.admin || session.user.admin);
  const requestedTab = params.get("tab");
  const activeTab =
    tabs.find((tab) => tab.value === requestedTab)?.value ?? "security";

  function handleTabsValueChange(tab: string) {
    setParams({ tab });
  }

  if (activeTab === "alerts")
    return <Navigate replace to="/monitoring?view=defaults" />;
  return (
    <>
      <PageHeader
        eyebrow="Workspace"
        title="Settings"
        description="Manage your account, access, and Shipyard installation."
      />
      <Tabs
        className="grid items-start gap-5 lg:grid-cols-[13.5rem_minmax(0,1fr)] lg:gap-6"
        orientation={sideNavigation ? "vertical" : "horizontal"}
        value={activeTab}
        onValueChange={handleTabsValueChange}
      >
        <TabsList
          aria-label="Settings sections"
          className="grid w-full grid-cols-2 items-stretch gap-1 rounded-xl border bg-card p-1.5 group-data-[orientation=horizontal]/tabs:h-auto sm:grid-cols-3 lg:grid-cols-1"
        >
          {tabs.map(({ value, label, icon: Icon }) => (
            <TabsTrigger
              key={value}
              value={value}
              className="h-full min-h-10 justify-start gap-2 rounded-lg px-2.5 py-2 text-left text-xs whitespace-normal text-muted-foreground hover:bg-muted data-[state=active]:border-primary/20 data-[state=active]:bg-primary/10 data-[state=active]:text-primary dark:data-[state=active]:border-primary/20 dark:data-[state=active]:bg-primary/10 dark:data-[state=active]:text-primary lg:text-sm"
            >
              <Icon aria-hidden="true" />
              {label}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="security">
          <Security session={session} />
          <PasswordSettings />
        </TabsContent>
        <TabsContent value="mcp">
          <McpAccess />
        </TabsContent>
        {session.user.admin && (
          <>
            <TabsContent value="updates">
              <SystemUpdates />
            </TabsContent>
            <TabsContent value="dashboard">
              <DashboardAccess />
            </TabsContent>
            <TabsContent value="certificates">
              <CertificateNetwork />
            </TabsContent>
            <TabsContent value="backup">
              <Backup session={session} />
            </TabsContent>
            <TabsContent value="jobs">
              <History type="jobs" />
            </TabsContent>
            <TabsContent value="users">
              <UserSettings session={session} />
            </TabsContent>
          </>
        )}
        <TabsContent value="audit">
          <History type="audit" />
        </TabsContent>
      </Tabs>
    </>
  );
}
