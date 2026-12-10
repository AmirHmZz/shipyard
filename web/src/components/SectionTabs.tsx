import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { useSyncExternalStore } from "react";

import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { cn } from "@/lib/utils";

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

export type SectionTabsProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  tabs: readonly {
    value: string;
    label?: string;
    icon: LucideIcon;
    disabled?: boolean;
    preload?: () => void;
  }[];
  children: ReactNode;
};
export function SectionTabs({
  label,
  value,
  onValueChange,
  tabs,
  children,
}: SectionTabsProps) {
  const sideNavigation = useSyncExternalStore(
    subscribeToSideNavigation,
    hasSideNavigation,
    getServerSideNavigation,
  );

  return (
    <Tabs
      className="grid items-start gap-5 lg:grid-cols-[13.5rem_minmax(0,1fr)] lg:gap-6"
      orientation={sideNavigation ? "vertical" : "horizontal"}
      value={value}
      onValueChange={onValueChange}
    >
      <TabsList
        aria-label={label}
        className="grid w-full grid-cols-2 items-stretch gap-1 rounded-xl border bg-card p-1.5 group-data-[orientation=horizontal]/tabs:h-auto sm:grid-cols-3 lg:grid-cols-1"
      >
        {tabs.map(({ value, label, icon: Icon, disabled, preload }) => (
          <TabsTrigger
            key={value}
            value={value}
            disabled={disabled}
            onMouseEnter={preload}
            onFocus={preload}
            className={cn(
              "h-full min-h-10 justify-start gap-2 rounded-lg px-2.5 py-2 text-left text-xs whitespace-normal text-muted-foreground hover:bg-muted data-[state=active]:border-primary/20 data-[state=active]:bg-primary/10 data-[state=active]:text-primary dark:data-[state=active]:border-primary/20 dark:data-[state=active]:bg-primary/10 dark:data-[state=active]:text-primary lg:text-sm",
              !label && "capitalize",
            )}
          >
            <Icon aria-hidden="true" />
            {label ?? value}
          </TabsTrigger>
        ))}
      </TabsList>
      {children}
    </Tabs>
  );
}
