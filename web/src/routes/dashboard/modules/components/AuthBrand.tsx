import { Anchor, GitBranch, Server } from "lucide-react";

export function AuthBrand() {
  return (
    <div className="hidden flex-col justify-between gap-12 bg-sidebar p-12 text-white lg:flex xl:p-16">
      <div className="flex items-center gap-3">
        <div className="flex size-10 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar">
          <Anchor className="size-6" />
        </div>
        <span className="text-xl font-semibold tracking-tight">
          shipyard<span className="text-sidebar-primary">.</span>
        </span>
      </div>
      <div className="max-w-lg">
        <h1 className="text-5xl leading-[1.15] font-semibold tracking-tight xl:text-6xl">
          A clear view.
          <br />
          <span className="text-sidebar-primary">A steady release.</span>
        </h1>
        <p className="mt-6 max-w-sm text-base leading-7 text-sidebar-foreground">
          From your repository to your server. Build, deploy, and roll back from
          one focused workspace.
        </p>
      </div>
      <div
        className="flex max-w-sm items-center text-sidebar-primary"
        aria-hidden="true"
      >
        <GitBranch className="size-5" />
        <div className="mx-4 flex-1 border-t border-dashed border-sidebar-primary/40" />
        <div className="rounded-xl border border-sidebar-primary/20 bg-sidebar-accent p-3">
          <Anchor className="size-6" />
        </div>
        <div className="mx-4 flex-1 border-t border-dashed border-sidebar-primary/40" />
        <Server className="size-5" />
      </div>
    </div>
  );
}
