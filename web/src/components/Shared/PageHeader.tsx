import type { ReactNode } from "react";

import { Fragment } from "react";
import { Link } from "react-router";

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { cn } from "@/lib/utils";

export type PageHeaderProps = {
  eyebrow?: string;
  breadcrumbs?: { label: string; to?: string }[];
  title: string;
  icon?: ReactNode;
  description?: ReactNode;
  children?: ReactNode;
  className?: string;
};

export function PageHeader({
  eyebrow,
  breadcrumbs,
  title,
  icon,
  description,
  children,
  className,
}: PageHeaderProps) {
  return (
    <div
      className={cn(
        "mb-6 flex flex-wrap items-center justify-between gap-x-5 gap-y-4",
        className,
      )}
    >
      <div className="min-w-0 max-w-full">
        {breadcrumbs?.length ? (
          <Breadcrumb className="mb-2">
            <BreadcrumbList>
              {breadcrumbs.map((crumb, index) => (
                <Fragment
                  key={JSON.stringify(
                    breadcrumbs
                      .slice(0, index + 1)
                      .map(({ to, label }) => to || label),
                  )}
                >
                  {index > 0 && <BreadcrumbSeparator />}
                  <BreadcrumbItem className="min-w-0">
                    {crumb.to ? (
                      <BreadcrumbLink
                        asChild
                        className="min-w-0 rounded-sm wrap-anywhere focus-visible:outline-2 focus-visible:outline-ring"
                      >
                        <Link to={crumb.to}>{crumb.label}</Link>
                      </BreadcrumbLink>
                    ) : (
                      <BreadcrumbPage className="[overflow-wrap:anywhere]">
                        {crumb.label}
                      </BreadcrumbPage>
                    )}
                  </BreadcrumbItem>
                </Fragment>
              ))}
            </BreadcrumbList>
          </Breadcrumb>
        ) : (
          eyebrow && (
            <div className="mb-1.5 text-[11px] font-semibold tracking-widest text-primary uppercase">
              {eyebrow}
            </div>
          )
        )}
        <div className="flex items-center gap-3">
          {icon}
          <h1 className="min-w-0 text-2xl leading-tight font-semibold tracking-tight sm:text-[28px] [overflow-wrap:anywhere]">
            {title}
          </h1>
        </div>
        {description && (
          <p className="mt-1.5 max-w-2xl text-sm leading-relaxed text-muted-foreground [overflow-wrap:anywhere]">
            {description}
          </p>
        )}
      </div>
      {children && (
        <div className="flex max-w-full flex-wrap items-center gap-2">
          {children}
        </div>
      )}
    </div>
  );
}
