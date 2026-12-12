import {
  ChevronDown,
  LogOut,
  Menu,
  Moon,
  Search,
  Settings2,
  Sun,
  PanelLeftClose,
  PanelLeftOpen,
} from "lucide-react";
import { Suspense } from "react";
import { Link, Outlet } from "react-router";

import type { Session } from "@/lib/api/types";

import { Loading } from "@/components/Shared";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import {
  Sheet,
  SheetContent,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";

import { useShellPage } from "../hooks";
import { Sidebar } from "./Sidebar";
import { WorkspaceSearch } from "./WorkspaceSearch";
export type ShellProps = { session: Session };
export function Shell({ session }: ShellProps) {
  const { state, derived, handlers } = useShellPage(session);
  const { search, mobile, dark, collapsed } = state;
  const { current, parentPath, parentLabel, page, initials } = derived;
  const {
    setSearch,
    setMobile,
    toggleTheme,
    signOut,
    closeMobile,
    openSearch,
    openSettings,
    toggleSidebar,
  } = handlers;
  return (
    <div
      className={cn(
        "min-h-screen",
        collapsed ? "[--sidebar-width:4rem]" : "[--sidebar-width:15rem]",
      )}
    >
      {/* Keep the icons aligned while the sidebar reveals or clips its labels. */}
      <aside
        id="desktop-sidebar"
        className="fixed inset-y-0 left-0 z-30 hidden w-(--sidebar-width) grid-cols-[calc(var(--sidebar-width)_-_1px)] grid-rows-[minmax(0,1fr)] overflow-x-clip border-r border-sidebar-border bg-sidebar whitespace-nowrap motion-safe:transition-[width] motion-safe:duration-200 motion-safe:ease-in-out lg:grid"
      >
        <Sidebar collapsed={collapsed} admin={session.user.admin} />
      </aside>
      <div className="lg:ml-(--sidebar-width) motion-safe:lg:transition-[margin-left] motion-safe:lg:duration-200 motion-safe:lg:ease-in-out">
        <header className="sticky top-0 z-20 flex h-16 items-center gap-1.5 border-b bg-card px-3 sm:gap-3 sm:px-5 md:px-8">
          <Button
            variant="ghost"
            size="icon"
            className="hidden lg:inline-flex"
            aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
            aria-expanded={!collapsed}
            aria-controls="desktop-sidebar"
            onClick={toggleSidebar}
          >
            {collapsed ? <PanelLeftOpen /> : <PanelLeftClose />}
          </Button>
          <Sheet open={mobile} onOpenChange={setMobile}>
            <SheetTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                aria-label="Open navigation"
                className="lg:hidden"
              >
                <Menu />
              </Button>
            </SheetTrigger>
            <SheetContent
              side="left"
              className="w-64 border-sidebar-border bg-sidebar p-0 text-sidebar-foreground"
            >
              <SheetTitle className="sr-only">Navigation</SheetTitle>
              <Sidebar close={closeMobile} admin={session.user.admin} />
            </SheetContent>
          </Sheet>
          <Breadcrumb aria-label="Workspace navigation" className="min-w-0">
            <BreadcrumbList className="flex-nowrap gap-1 text-xs sm:gap-2 md:text-sm">
              <BreadcrumbItem className="hidden sm:inline-flex">
                <BreadcrumbLink asChild>
                  <Link to="/">Workspace</Link>
                </BreadcrumbLink>
              </BreadcrumbItem>
              <BreadcrumbSeparator className="hidden sm:inline" />
              <BreadcrumbItem className="min-w-0">
                {current ? (
                  <BreadcrumbLink
                    asChild
                    className="max-w-24 truncate sm:max-w-40"
                  >
                    <Link to={parentPath}>{parentLabel}</Link>
                  </BreadcrumbLink>
                ) : (
                  <BreadcrumbPage className="truncate font-medium">
                    {page}
                  </BreadcrumbPage>
                )}
              </BreadcrumbItem>
              {current && (
                <>
                  <BreadcrumbSeparator className="shrink-0" />
                  <BreadcrumbItem className="min-w-0">
                    <BreadcrumbPage className="max-w-24 truncate font-medium sm:max-w-40">
                      {current.name}
                    </BreadcrumbPage>
                  </BreadcrumbItem>
                </>
              )}
            </BreadcrumbList>
          </Breadcrumb>
          <Button
            variant="ghost"
            aria-label="Search your workspace"
            aria-keyshortcuts="Control+k Meta+k"
            size="icon"
            className="ml-auto text-muted-foreground sm:w-44 sm:justify-start sm:border sm:bg-background sm:px-3 sm:text-xs sm:font-normal sm:hover:border-input sm:hover:bg-muted lg:w-60"
            onClick={openSearch}
          >
            <Search />
            <span className="hidden sm:inline">
              Search<span className="hidden lg:inline"> workspace</span>
            </span>
            <kbd
              aria-hidden="true"
              className="ml-auto hidden rounded border bg-card px-1.5 py-0.5 font-mono text-[10px] sm:block"
            >
              Ctrl / ⌘ K
            </kbd>
          </Button>
          <Button
            variant="ghost"
            size="icon"
            aria-label={dark ? "Use light theme" : "Use dark theme"}
            className="text-muted-foreground"
            onClick={toggleTheme}
          >
            {dark ? <Sun /> : <Moon />}
          </Button>
          <Separator orientation="vertical" className="hidden !h-5 sm:block" />
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                className="size-auto gap-2 p-1"
                aria-label={session.user.name}
              >
                <Avatar className="size-8">
                  <AvatarFallback className="bg-accent text-xs font-semibold text-accent-foreground">
                    {initials}
                  </AvatarFallback>
                </Avatar>
                <span className="hidden max-w-32 truncate text-[13px] xl:block">
                  {session.user.name}
                </span>
                <ChevronDown className="hidden size-3.5 text-muted-foreground sm:block" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuLabel className="max-w-64 text-xs break-all text-muted-foreground">
                {session.user.email}
              </DropdownMenuLabel>
              <DropdownMenuSeparator />
              <DropdownMenuItem onClick={openSettings}>
                <Settings2 />
                Account settings
              </DropdownMenuItem>
              <DropdownMenuItem onClick={signOut}>
                <LogOut />
                Sign out
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </header>
        <main className="mx-auto max-w-[1520px] px-4 pt-5 pb-12 sm:px-6 md:px-8 md:pt-7">
          {session.maintenance && (
            <Alert className="mb-6">
              <AlertDescription>
                Maintenance mode is enabled. New operations are paused; running
                applications are unaffected.
              </AlertDescription>
            </Alert>
          )}
          <Suspense fallback={<Loading />}>
            <Outlet context={session} />
          </Suspense>
        </main>
      </div>
      <WorkspaceSearch open={search} onOpenChange={setSearch} />
    </div>
  );
}
