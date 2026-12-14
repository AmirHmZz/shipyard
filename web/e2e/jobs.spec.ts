import type { Page } from "@playwright/test";

import { expect, test } from "@playwright/test";

import { buildInfoFixture } from "./build-info";

async function jobFixture(page: Page, canWrite = true, workload = "job") {
  const writes: { path: string; body: Record<string, unknown> }[] = [];
  let serviceJobs: Record<string, unknown>[] = [];
  let policy = {
    version: 1,
    enabled: false,
    cron: "0 2 * * *",
    timezone: "Asia/Tehran",
    timeoutSeconds: 1800,
    retries: 1,
    retryDelaySeconds: 60,
    nextDue: null,
    upcoming: ["2026-10-24T02:00:00Z"],
  };
  const base = {
    id: "finished-run",
    applicationId: "app",
    releaseId: "old-release",
    state: "succeeded",
    trigger: "manual",
    actor: "operator",
    policy,
    createdAt: "2026-10-23T00:00:00Z",
    finishedAt: "2026-10-23T00:00:01Z",
    retryAt: null,
    error: "",
    cleanupPending: false,
    attempts: [],
  };
  let runs = [base];
  function resource(id: string, kind: string, parentId = "", data = {}) {
    return {
      id,
      kind,
      parentId,
      name: id,
      data,
      version: 1,
      teamId: "team",
      variables: {},
      secretKeys: [],
      canWrite,
      createdAt: "2026-10-23T00:00:00Z",
      updatedAt: "2026-10-23T00:00:00Z",
    };
  }
  const app = resource("app", "application", "environment", {
    workload,
    source: "compose",
    engine: "compose",
    jobService: "task",
    serverId: "server",
    context: ".",
    file: "compose.yaml",
  });
  await page.route("**/api/v1/**", async function api(route) {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    if (path.endsWith("/version"))
      return route.fulfill({ json: buildInfoFixture });
    if (path.endsWith("/telemetry"))
      return route.fulfill({ json: { dsn: "" } });
    if (path.endsWith("/auth/me"))
      return route.fulfill({
        json: {
          user: {
            email: "jobs@test.invalid",
            totp: false,
            id: "operator",
            name: "Operator",
            admin: canWrite,
          },
          csrf: "csrf",
        },
      });
    if (path.endsWith("/resources")) {
      if (request.method() === "POST") {
        const body = request.postDataJSON();
        writes.push({ path, body });
        return route.fulfill({
          json: { ...app, name: body.name, data: body.data },
        });
      }
      return route.fulfill({
        json: [
          resource("team", "team"),
          resource("project", "project", "team"),
          resource("environment", "environment", "project"),
          resource("server", "server"),
          app,
        ],
      });
    }
    if (path.endsWith("/runtime"))
      return route.fulfill({
        json: {
          status: workload === "job" ? "prepared" : "stopped",
          releaseId: "current-release",
          containers: [],
          targets: [],
        },
      });
    if (path.endsWith("/jobs")) {
      if (request.method() === "PUT") {
        const body = request.postDataJSON();
        writes.push({ path, body });
        const job = { ...body, id: "refresh", version: 1 };
        serviceJobs = [
          {
            ...job,
            enabled: false,
            cron: "",
            timezone: "UTC",
            lastRunState: "succeeded",
          },
        ];
        return route.fulfill({ json: job });
      }
      return route.fulfill({
        json: { items: serviceJobs, services: ["task"] },
      });
    }
    if (path.endsWith("/job-settings")) {
      if (request.method() === "PUT") {
        const body = request.postDataJSON();
        writes.push({ path, body });
        if (body.version !== policy.version)
          return route.fulfill({
            status: 409,
            json: { error: "Job settings changed; reload before saving" },
          });
        policy = { ...policy, ...body, version: policy.version + 1 };
      }
      return route.fulfill({
        json: {
          ...policy,
          cron: url.searchParams.get("cron") || policy.cron,
          timezone: url.searchParams.get("timezone") || policy.timezone,
        },
      });
    }
    if (
      (request.method() === "DELETE" && path.includes("/runs/")) ||
      path.endsWith("/runs/delete")
    ) {
      const ids =
        request.method() === "DELETE"
          ? [path.split("/").at(-1)]
          : request.postDataJSON().ids;
      writes.push({ path, body: { ids } });
      runs = runs.filter((run) => !ids.includes(run.id));
      return route.fulfill({ json: { ok: true } });
    }
    if (path.endsWith("/runs")) {
      if (request.method() === "POST") {
        writes.push({ path, body: request.postDataJSON() });
        runs = [
          {
            ...base,
            id: "new-run",
            releaseId: "current-release",
            state: "queued",
            finishedAt: "",
            cleanupPending: true,
          },
          ...runs,
        ];
        return route.fulfill({ status: 202, json: runs[0] });
      }
      return route.fulfill({
        json: {
          items: runs,
          nextCursor: "",
          activeRun:
            runs.find(function active(run) {
              return ["queued", "running", "retry_wait", "cancelling"].includes(
                run.state,
              );
            }) || null,
        },
      });
    }
    if (path.endsWith("/cancel")) {
      writes.push({ path, body: {} });
      runs = runs.map(function cancel(run) {
        return run.id === path.split("/").at(-2)
          ? { ...run, state: "cancelled", cleanupPending: false }
          : run;
      });
      return route.fulfill({ json: runs[0] });
    }
    if (path.endsWith("/events"))
      return route.fulfill({
        contentType: "text/event-stream",
        body: `id: 1\nevent: log\ndata: {"message":"job output [REDACTED]"}\n\nevent: status\ndata: {"state":"succeeded","cleanupPending":false}\n\n`,
      });
    if (path.includes("/runs/"))
      return route.fulfill({
        json: runs.find(function selected(run) {
          return run.id === path.split("/").at(-1);
        }),
      });
    if (
      path.endsWith("/deployments") ||
      path.endsWith("/metrics") ||
      path.endsWith("/releases")
    )
      return route.fulfill({ json: [] });
    if (path.endsWith("/compose"))
      return route.fulfill({
        json: {
          version: 1,
          yaml: "services:\n  task:\n    image: busybox:1.37.0\n",
        },
      });
    if (path.endsWith("/services"))
      return route.fulfill({
        json: [{ name: "task", replicas: 1, ignoredPorts: false }],
      });
    throw new Error(`Unexpected API ${request.method()} ${path}`);
  });
  return {
    writes,
    addFinishedRun: function addFinishedRun() {
      runs.push({ ...base, id: "second-finished-run" });
    },
    bumpVersion: function bump() {
      policy = { ...policy, version: policy.version + 1, cron: "0 6 * * *" };
    },
  };
}

test("image-backed service app configures and runs a job from its app tab", async ({
  page,
}) => {
  const fixture = await jobFixture(page, true, "service");
  await page.goto("/applications/app");
  const jobsTab = page
    .getByRole("tablist", { name: "Application sections" })
    .getByRole("tab", { name: /^jobs$/i });
  await jobsTab.click();
  await expect(
    page.getByRole("link", { name: "Jobs", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "New job" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Refresh catalogue");
  await page.getByLabel("Executable").fill("sh");
  await page.getByLabel("Arguments, one per line").fill("-c\necho ready");
  await page.getByRole("button", { name: "Save job" }).click();
  await expect(
    page.getByRole("heading", { name: "Refresh catalogue" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "All jobs" }).click();
  const row = page.getByRole("row", { name: /Refresh catalogue/ });
  await expect(row).toContainText("task");
  await expect(row).toContainText("Manual");
  await expect(row).toContainText(/succeeded/i);
  await row.getByRole("button", { name: "Refresh catalogue" }).click();
  await expect(page).toHaveURL(/job=refresh/);
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Refresh catalogue" }),
  ).toBeVisible();
  await expect
    .poll(() => fixture.writes)
    .toEqual([
      expect.objectContaining({
        body: expect.objectContaining({
          service: "task",
          command: ["sh", "-c", "echo ready"],
        }),
      }),
    ]);
  const queued = page.waitForRequest((request) => {
    const url = new URL(request.url());
    return (
      request.method() === "POST" &&
      url.pathname.endsWith("/runs") &&
      url.searchParams.get("jobId") === "refresh"
    );
  });
  await page.getByRole("button", { name: "Run now" }).click();
  await queued;
});

test("application sections stick and scroll independently on short desktop screens", async ({
  page,
}, testInfo) => {
  test.skip(
    testInfo.project.name !== "desktop",
    "The side menu is a desktop layout",
  );
  await page.setViewportSize({ width: 1440, height: 420 });
  await jobFixture(page, true, "service");
  await page.goto("/applications/app?tab=jobs");
  await page.getByRole("button", { name: "New job" }).click();
  const menu = page.getByRole("tablist", { name: "Application sections" });
  await page.evaluate(() => window.scrollTo(0, 420));
  await expect
    .poll(() => menu.evaluate((node) => node.getBoundingClientRect().top))
    .toBeCloseTo(80, 0);
  await menu.evaluate((node) => {
    node.scrollTop = node.scrollHeight;
  });
  await expect(menu.getByRole("tab", { name: /^terminal$/i })).toBeInViewport();
});

test("Jobs show prepared status and hide service-only controls", async function overview({
  page,
}) {
  await jobFixture(page);
  await page.goto("/applications/app");
  await expect(page.getByText("Job overview", { exact: true })).toBeVisible();
  await expect(page.getByText("prepared", { exact: true })).toBeVisible();
  await expect(page.getByRole("tab", { name: /^runs$/i })).toBeVisible();
  await expect(page.getByRole("tab", { name: /^domains$/i })).toHaveCount(0);
  await page.getByRole("button", { name: "Application actions" }).click();
  await expect(
    page.getByRole("menuitem", { name: "Fresh deploy" }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("menuitem", { name: "Restart", exact: true }),
  ).toHaveCount(0);
});
test("create a Compose Job with explicit target and no readiness controls", async function creation({
  page,
}) {
  const fixture = await jobFixture(page);
  await page.goto("/configure/application/new?parent=environment");
  await page.getByLabel("Name", { exact: true }).fill("Nightly job");
  await page
    .getByRole("combobox", { name: "Select Workload", exact: true })
    .click();
  await page.getByRole("option", { name: "Job", exact: true }).click();
  await page
    .getByRole("combobox", { name: "Select Source", exact: true })
    .click();
  await page
    .getByRole("option", { name: "Direct Compose", exact: true })
    .click();
  await page.getByLabel("Job target service", { exact: true }).fill("task");
  await page
    .getByRole("combobox", { name: "Select server", exact: true })
    .click();
  await page.getByRole("option", { name: "server", exact: true }).click();
  await expect(
    page.getByRole("combobox", {
      name: "Select Readiness policy",
      exact: true,
    }),
  ).toHaveCount(0);
  const editor = page.getByRole("textbox", {
    name: "Compose YAML",
    exact: true,
  });
  await editor.focus();
  await editor.press("ControlOrMeta+a");
  await editor.press("Backspace");
  await editor.evaluate(function paste(node) {
    const data = new DataTransfer();
    data.setData(
      "text/plain",
      "services:\n  task:\n    image: busybox:1.37.0\n    command: [echo, done]\n",
    );
    node.dispatchEvent(
      new ClipboardEvent("paste", {
        clipboardData: data,
        bubbles: true,
        cancelable: true,
      }),
    );
  });
  await page
    .getByRole("button", { name: "Save application", exact: true })
    .click();
  await expect(page).toHaveURL(/applications\/app$/);
  expect(fixture.writes[0].body).toMatchObject({
    data: {
      workload: "job",
      source: "compose",
      jobService: "task",
      previews: false,
      readinessChecks: [],
    },
  });
});
test("Job runs use current release, prevent overlap, cancel, and replay logs", async function executions({
  page,
}) {
  const fixture = await jobFixture(page);
  await page.goto("/applications/app?tab=runs");
  await page.getByRole("button", { name: "Run again", exact: true }).click();
  await expect(page.getByText("Run new-run", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Run now", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByText("job output [REDACTED]", { exact: false }),
  ).toBeVisible();
  expect(fixture.writes[0].body).toEqual({
    idempotencyKey: expect.any(String),
  });
  await page.getByRole("button", { name: "Cancel run", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Run now", exact: true }),
  ).toBeEnabled();
  await expect(
    page.getByText("current-release", { exact: true }),
  ).toBeVisible();
});
test("Job schedule previews timezone and saves bounded policy", async function schedule({
  page,
}) {
  const fixture = await jobFixture(page);
  await page.goto("/applications/app?tab=schedule");
  await page.getByRole("checkbox", { name: /^Enable schedule/ }).check();
  await page
    .getByRole("textbox", { name: "Cron expression" })
    .fill("*/15 * * * *");
  await page
    .getByRole("textbox", { name: "Timezone", exact: true })
    .fill("UTC");
  await page.getByRole("spinbutton", { name: "Additional retries" }).fill("2");
  await page.getByRole("button", { name: "Preview schedule" }).click();
  await expect(
    page.getByText("UTC · Schedule preview", { exact: true }),
  ).toBeVisible();
  expect(fixture.writes).toHaveLength(0);
  await page
    .getByRole("textbox", { name: "Cron expression" })
    .fill("0 4 * * *");
  await page
    .getByRole("textbox", { name: "Timezone", exact: true })
    .fill("Europe/Paris");
  await page.getByRole("button", { name: "Save job settings" }).click();
  await expect(
    page.getByText("Job settings saved", { exact: true }),
  ).toBeVisible();
  expect(fixture.writes[0].body).toMatchObject({
    version: 1,
    cron: "0 4 * * *",
    timezone: "Europe/Paris",
    retries: 2,
    enabled: true,
  });
  await expect(
    page.getByText("Europe/Paris · Saved schedule", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("UTC · Schedule preview", { exact: true }),
  ).toHaveCount(0);
  const cron = page.getByRole("textbox", { name: "Cron expression" });
  await cron.fill("0 5 * * *");
  fixture.bumpVersion();
  const save = page.getByRole("button", { name: "Save job settings" });
  await expect(save).toBeDisabled();
  await expect(cron).toHaveValue("0 5 * * *");
  await page.getByRole("button", { name: "Reload saved settings" }).click();
  await expect(cron).toHaveValue("0 6 * * *");
  await expect(save).toBeEnabled();
  expect(fixture.writes).toHaveLength(1);
});
test("Job viewers can inspect runs but cannot execute or change policy", async function permissions({
  page,
}) {
  const fixture = await jobFixture(page, false);
  await page.goto("/applications/app?tab=runs");
  await expect(
    page.getByRole("button", { name: "Run now", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByRole("button", { name: "Run again", exact: true }),
  ).toBeDisabled();
  await page.getByRole("tab", { name: /^schedule$/i }).click();
  await expect(
    page.getByRole("button", { name: "Save job settings" }),
  ).toBeDisabled();
  expect(fixture.writes).toHaveLength(0);
});

test("delete one finished run with confirmation", async function deletion({
  page,
}) {
  const fixture = await jobFixture(page);
  await page.goto("/applications/app?tab=runs");
  await page.getByRole("button", { name: "Delete run", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(fixture.writes).toHaveLength(0);
  await page.getByRole("button", { name: "Delete runs", exact: true }).click();
  await expect(page.getByText("No job runs", { exact: true })).toBeVisible();
  expect(fixture.writes[0].path).toContain("/runs/finished-run");
});

test("bulk-delete selected finished runs", async function bulkDeletion({
  page,
}) {
  const fixture = await jobFixture(page);
  fixture.addFinishedRun();
  await page.goto("/applications/app?tab=runs");
  await page
    .getByRole("checkbox", { name: "Select run finished-run", exact: true })
    .check();
  await expect(
    page.getByRole("checkbox", {
      name: "Select all finished runs on this page",
    }),
  ).toHaveAttribute("aria-checked", "mixed");
  await page
    .getByRole("checkbox", { name: "Select all finished runs on this page" })
    .check();
  await page.getByRole("button", { name: "Delete selected (2)" }).click();
  await expect(page.getByRole("dialog")).toContainText("Delete 2 job runs?");
  await page.getByRole("button", { name: "Delete runs", exact: true }).click();
  await expect(page.getByText("No job runs", { exact: true })).toBeVisible();
  expect(fixture.writes[0]).toMatchObject({
    path: "/api/v1/applications/app/runs/delete",
    body: { ids: ["finished-run", "second-finished-run"] },
  });
});

for (const theme of ["light", "dark"]) {
  test(`job pages fit the viewport in ${theme} theme`, async function layout({
    page,
  }, info) {
    await page.addInitScript(
      (value) => localStorage.setItem("shipyard-theme:v1", value),
      theme,
    );
    const fixture = await jobFixture(page);
    for (const tab of ["overview", "runs", "schedule"]) {
      await page.goto(`/applications/app?tab=${tab}`);
      const panel = page.getByRole("tabpanel");
      await expect(panel).toBeVisible();
      if (tab === "overview")
        await expect(
          panel.getByRole("heading", { name: "Prepared release" }),
        ).toBeVisible();
      if (tab === "runs")
        await expect(
          panel.getByRole("button", { name: "Details", exact: true }),
        ).toBeVisible();
      if (tab === "schedule")
        await expect(
          panel.getByRole("heading", { name: "Execution policy", exact: true }),
        ).toBeVisible();
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBeTruthy();
      await page.screenshot({
        path: info.outputPath(`${tab}-${theme}.png`),
        fullPage: true,
      });
    }
    expect(fixture.writes).toHaveLength(0);
  });
}
