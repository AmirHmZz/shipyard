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
import { Navigate, useSearchParams } from "react-router";

import type { Session } from "@/lib/api/types";

import { SectionTabs } from "@/components/SectionTabs";
import { PageHeader } from "@/components/Shared";
import { TabsContent } from "@/components/ui/tabs";

import { Backup } from "./Backup";
import { CertificateNetwork } from "./CertificateNetwork";
import { DashboardAccess } from "./DashboardAccess";
import { History } from "./History";
import { McpAccess } from "./McpAccess";
import { McpOAuthConsent } from "./McpOAuthConsent";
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

export type SettingsMainViewProps = { session: Session };
export function SettingsMainView({ session }: SettingsMainViewProps) {
  const [params, setParams] = useSearchParams();
  const tabs = settingsTabs.filter((tab) => !tab.admin || session.user.admin);
  const requestedTab = params.get("tab");
  const oauthRequest = params.get("mcpOAuth");
  const activeTab =
    tabs.find((tab) => tab.value === requestedTab)?.value ?? "security";

  function handleTabsValueChange(tab: string) {
    setParams({ tab });
  }

  if (oauthRequest) return <McpOAuthConsent request={oauthRequest} />;
  if (activeTab === "alerts")
    return <Navigate replace to="/monitoring?view=defaults" />;
  return (
    <>
      <PageHeader
        eyebrow="Workspace"
        title="Settings"
        description="Manage your account, access, and Shipyard installation."
      />
      <SectionTabs
        label="Settings sections"
        tabs={tabs}
        value={activeTab}
        onValueChange={handleTabsValueChange}
      >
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
      </SectionTabs>
    </>
  );
}
