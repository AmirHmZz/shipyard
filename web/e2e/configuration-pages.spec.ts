import type { Page } from "@playwright/test";

import { test, expect } from "@playwright/test";

import { buildInfoFixture } from "./build-info";
import { jsonObject } from "./json";
async function mock(page: Page, admin = true) {
  function resource(id: string, kind: string, parentId = "", data = {}) {
    return {
      variables: {},
      id,
      kind,
      parentId,
      data,
      name: id,
      teamId: "team",
      version: 1,
      canWrite: true,
      secretKeys: [],
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    };
  }
  const resources = [
    resource("team", "team"),
    resource("project", "project", "team"),
    resource("env", "environment", "project"),
    resource("server", "server"),
    resource("cloudflare", "dns", "", { provider: "cloudflare" }),
    resource("arvan", "dns", "", { provider: "arvancloud" }),
    resource("zone", "zone", "cloudflare", {
      domain: "example.com",
      providerZoneId: "existing",
    }),
    resource("other-zone", "zone", "arvan", { domain: "other.example" }),
    resource("app", "application", "env", {
      source: "git",
      engine: "compose",
      serverId: "server",
      gitId: "git",
      repository: "owner/repo",
      branch: "main",
      context: ".",
      file: "compose.yaml",
    }),
    resource("git", "git", "", { provider: "gitea" }),
    resource("shared", "network", "server", {
      serverId: "server",
      dockerId: "docker-shared",
      dockerName: "shared",
      status: "ready",
      subnet: "172.25.0.0/24",
    }),
  ];
  const writes: { path: string; body: Record<string, unknown> }[] = [];
  let zoneFailure = false;
  let zoneGrant = { mode: "whole", patterns: [] };
  const profiles: {
    id: string;
    name: string;
    usernames: string[];
    version: number;
    appliedVersion: number;
  }[] = [];
  await page.route("**/api/v1/**", async (route) => {
    const req = route.request(),
      path = new URL(req.url()).pathname;
    if (path.endsWith("/version"))
      return route.fulfill({ json: buildInfoFixture });
    if (path.endsWith("/telemetry"))
      return route.fulfill({ json: { dsn: "" } });
    if (path === "/api/v1/teams/team/ingress-addresses")
      return route.fulfill({
        json: [{ id: "ingress", serverId: "server", address: "192.0.2.10" }],
      });
    if (path.endsWith("/auth/me"))
      return route.fulfill({
        json: {
          user: {
            email: "user@example.test",
            totp: false,
            id: "user",
            name: "User",
            admin,
          },
          csrf: "csrf",
        },
      });
    if (path === "/api/v1/zones/zone/grants")
      return route.fulfill({ json: [{ teamId: "team", ...zoneGrant }] });
    if (path === "/api/v1/zones/zone/grants/team") {
      zoneGrant = req.postDataJSON();
      writes.push({ path, body: zoneGrant });
      return route.fulfill({ json: { ok: true } });
    }
    if (path === "/api/v1/applications/app/domain-access")
      return route.fulfill({
        json: [
          {
            zoneId: "zone",
            domain: "example.com",
            mode: "scoped",
            patterns: ["api.example.com", "*.preview.example.com"],
          },
        ],
      });
    if (path === "/api/v1/applications/app/auth-profiles") {
      if (req.method() === "GET") return route.fulfill({ json: profiles });
      const { name, users } = req.postDataJSON();
      const profile = {
        id: "10a650dc-9ba7-4e31-9845-72d0641c19b2",
        name,
        usernames: users.map(({ username }: { username: string }) => username),
        version: 1,
        appliedVersion: 0,
      };
      profiles.push(profile);
      return route.fulfill({ json: profile });
    }
    if (path.endsWith("/records")) return route.fulfill({ json: [] });
    if (path.endsWith("/resources")) {
      if (req.method() === "GET") return route.fulfill({ json: resources });
      const body = req.postDataJSON();
      writes.push({ path, body });
      const saved = resource("created", body.kind, body.parentId, body.data);
      resources.push(saved);
      return route.fulfill({ json: saved });
    }
    if (path.endsWith("/zones"))
      return zoneFailure
        ? route.fulfill({
            status: 502,
            json: { error: "Provider temporarily unavailable" },
          })
        : route.fulfill({
            json: [
              { id: "existing", name: "example.com" },
              { id: "new", name: "new.example.org" },
            ],
          });
    if (path.endsWith("/services"))
      return route.fulfill({
        json: [
          { name: "web", replicas: 1, ignoredPorts: true },
          { name: "worker", replicas: 1, ignoredPorts: false },
        ],
      });
    if (path === "/api/v1/routes/created/status")
      return route.fulfill({
        json: {
          routeId: "created",
          domain: "api.example.com",
          dns: "ready",
          propagation: "ready",
          certificate: "ready",
          routing: "pending",
          expiresAt: null,
          records: [],
          error: "HAProxy rejected the configuration",
        },
      });
    if (path.endsWith("/networking")) {
      if (req.method() === "GET")
        return route.fulfill({
          json: {
            version: resources.find((r) => r.id === "app")!.version,
            services: {},
            pending: false,
          },
        });
      writes.push({ path, body: req.postDataJSON() });
      return route.fulfill({ json: { ok: true } });
    }
    if (path.endsWith("/published-ports")) {
      writes.push({ path, body: req.postDataJSON() });
      return route.fulfill({ json: { ok: true } });
    }
    if (path.startsWith("/api/v1/resources/")) {
      const saved = resources.find((r) => r.id === path.split("/").at(-1))!;
      if (req.method() === "GET") return route.fulfill({ json: saved });
      const body = req.postDataJSON();
      writes.push({ path, body });
      Object.assign(saved, { data: body.data, version: saved.version + 1 });
      return route.fulfill({ json: saved });
    }
    if (path.endsWith("/runtime"))
      return route.fulfill({ json: { status: "stopped" } });
    if (
      path.endsWith("/metrics") ||
      path.endsWith("/releases") ||
      path.endsWith("/deployments") ||
      path.endsWith("/repositories") ||
      path.endsWith("/branches")
    )
      return route.fulfill({ json: [] });
    if (path.endsWith("/networks"))
      return route.fulfill({
        json: [
          {
            EnableIPv6: false,
            IPAM: { Config: [] },
            Containers: {},
            Id: "external",
            Name: "external",
            Driver: "bridge",
            Labels: {},
          },
          {
            EnableIPv6: false,
            IPAM: { Config: [] },
            Containers: {},
            Id: "default",
            Name: "bridge",
            Driver: "bridge",
            Labels: {},
          },
        ],
      });
    if (path.endsWith("/haproxy"))
      return route.fulfill({
        json: {
          lastJobId: "",
          appliedAt: null,
          apply: null,
          version: 0,
          bindings: {},
          frontends: [
            {
              applicationId: "",
              applicationName: "",
              id: "web",
              name: "Web",
              protocol: "HTTP / HTTPS / gRPC",
              ports: [80, 443],
              addresses: ["0.0.0.0"],
              defaultAddresses: ["0.0.0.0"],
              useDefaults: true,
            },
          ],
          image: "haproxy:3.5-alpine",
        },
      });
    throw new Error(`Unexpected ${req.method()} ${path}`);
  });
  return {
    writes,
    resources,
    failZones: (fail: boolean) => {
      zoneFailure = fail;
    },
  };
}
test("long application and server forms are pages with unsaved-change protection", async ({
  page,
}, info) => {
  await mock(page);
  await page.goto("/projects/project");
  await page.getByRole("button", { name: "Application", exact: true }).click();
  await expect(page).toHaveURL(/\/configure\/application\/new/);
  await expect(
    page.getByRole("heading", { name: "New application", exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByLabel("Name", { exact: true }).fill("Unsaved app");
  await page
    .getByRole("link", { name: "Workspace", exact: true })
    .last()
    .click();
  const confirm = page.getByRole("dialog", {
    name: "Discard unsaved changes?",
  });
  await expect(confirm).toBeVisible();
  await confirm.getByRole("button", { name: "Confirm", exact: true }).click();
  await expect(page).toHaveURL(/\/projects\/project$/);
  await page.goto("/servers");
  await page
    .getByRole("button", { name: "Connect server", exact: true })
    .first()
    .click();
  await expect(page).toHaveURL(/\/configure\/server\/new/);
  await expect(
    page.getByText("Preview base domain (optional)", { exact: true }),
  ).toHaveCount(0);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.screenshot({
    path: info.outputPath("server-page.png"),
    fullPage: true,
  });
});
test("zone creation discovers domains and shows provider logos without naming fields", async ({
  page,
}, info) => {
  const state = await mock(page);
  state.failZones(true);
  await page.goto("/dns");
  await expect(page.getByRole("button", { name: "Browse zones" })).toHaveCount(
    0,
  );
  await page.getByRole("button", { name: "Add zone", exact: true }).click();
  await expect(page).toHaveURL(/\/configure\/zone\/new/);
  await expect(page.getByLabel("Name", { exact: true })).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Add DNS provider" }),
  ).toHaveCount(0);
  const provider = page.getByRole("combobox", {
    name: "Select DNS provider",
    exact: true,
  });
  await provider.click();
  await expect(
    page
      .getByRole("option", { name: "cloudflare", exact: true })
      .locator("img"),
  ).toHaveAttribute("src", "/brands/cloudflare.svg");
  await page.getByRole("option", { name: "cloudflare", exact: true }).click();
  await expect(
    page.getByText("Provider temporarily unavailable"),
  ).toBeVisible();
  state.failZones(false);
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  const zone = page.getByRole("combobox", {
    name: "Select available domain",
    exact: true,
  });
  await zone.click();
  await expect(
    page.getByRole("option", { name: "example.com", exact: true }),
  ).toHaveCount(0);
  await page
    .getByRole("option", { name: "new.example.org", exact: true })
    .click();
  await page.screenshot({
    path: info.outputPath("zone-page.png"),
    fullPage: true,
  });
  await page.getByRole("button", { name: "Save zone", exact: true }).click();
  await expect.poll(() => state.writes.length).toBe(1);
  expect(state.writes[0].body).toMatchObject({
    name: "new.example.org",
    data: { domain: "new.example.org", providerZoneId: "new" },
  });
});
test("admins can narrow a team's whole-zone grant in one save", async ({
  page,
}) => {
  const { writes } = await mock(page);
  await page.goto("/dns/zone");
  await page.getByRole("button", { name: "Team access" }).click();
  await page.getByRole("combobox", { name: "Team", exact: true }).click();
  await page.getByRole("option", { name: "team · Whole zone" }).click();
  await page.getByRole("combobox", { name: "Access", exact: true }).click();
  await page.getByRole("option", { name: "Specific hostnames" }).click();
  await page
    .getByLabel("Allowed hostnames")
    .fill("api.example.com\n*.preview.example.com");
  await page.getByRole("button", { name: "Save access" }).click();
  await expect
    .poll(() => writes)
    .toEqual([
      {
        path: "/api/v1/zones/zone/grants/team",
        body: {
          mode: "scoped",
          patterns: ["api.example.com", "*.preview.example.com"],
        },
      },
    ]);
  await expect(
    page.getByRole("combobox", { name: "Team", exact: true }),
  ).toContainText("Specific hostnames");
});

test("routes select zones and Compose services and only offer secure protocols", async ({
  page,
}) => {
  const state = await mock(page);
  await page.goto("/configure/route/new?parent=app&return=/applications/app");
  await expect(page.getByLabel("Name", { exact: true })).toHaveCount(0);
  await page.getByRole("combobox", { name: "Select connected zone" }).click();
  await expect(page.getByRole("option", { name: "other.example" })).toHaveCount(
    0,
  );
  await page.getByRole("option", { name: "example.com", exact: true }).click();
  await expect(
    page.getByText("Allowed hostnames: api.example.com, *.preview.example.com"),
  ).toBeVisible();
  await page.getByLabel("Subdomain", { exact: true }).fill("api");
  await page.getByRole("combobox", { name: "Select Compose service" }).click();
  await page.getByRole("option", { name: "web", exact: true }).click();
  await page.getByLabel("Container port", { exact: true }).fill("8080");
  await page.getByRole("combobox", { name: "Ingress IP", exact: true }).click();
  await page.getByRole("option", { name: "192.0.2.10", exact: true }).click();
  await page.getByRole("combobox", { name: "Select Protocol" }).click();
  await expect(
    page.getByRole("option", { name: "HTTPS", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("option", { name: "gRPC", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("option", { name: "TCP", exact: true }),
  ).toBeVisible();
  await page.getByRole("option", { name: "TCP", exact: true }).click();
  await page.getByRole("combobox", { name: "Select TLS mode" }).click();
  await expect(
    page.getByRole("option", { name: "off", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("option", { name: "TLS passthrough" }).click();
  await expect(
    page.getByText("Verified TLS to backend", { exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByText("Redirect HTTP to HTTPS", { exact: true }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Save route" }).click();
  await expect.poll(() => state.writes.length).toBe(1);
  expect(state.writes[0].body.data).toMatchObject({
    domain: "api.example.com",
    service: "web",
    tls: "passthrough",
    protocol: "tcp",
  });
  expect(state.writes[0].body.data).not.toHaveProperty("redirect");
  expect(state.writes[0].body).not.toHaveProperty("name");
});
test("HTTPS route rate limits validate, save, and can be removed", async ({
  page,
}) => {
  const state = await mock(page);
  await page.goto("/applications/app?tab=domains");
  await page.getByRole("button", { name: "Add route", exact: true }).click();
  await expect(page).toHaveURL(/\/configure\/route\/new/);
  await page.getByRole("combobox", { name: "Select connected zone" }).click();
  await page.getByRole("option", { name: "example.com", exact: true }).click();
  await page.getByLabel("Subdomain", { exact: true }).fill("api");
  await page.getByRole("combobox", { name: "Select Compose service" }).click();
  await page.getByRole("option", { name: "web", exact: true }).click();
  await page.getByLabel("Container port", { exact: true }).fill("8080");

  const add = page.getByRole("button", { name: "Add rate limit" });
  await page.getByRole("combobox", { name: "Ingress IP", exact: true }).click();
  await page.getByRole("option", { name: "192.0.2.10", exact: true }).click();
  const paths = page.getByLabel("Path", { exact: true });
  const save = page.getByRole("button", { name: "Save route" });
  const remove = page.getByRole("button", { name: "Remove rule" });
  await add.click();
  await paths.fill("/api");
  await expect(page.getByLabel("Requests", { exact: true })).toHaveValue("60");
  await expect(page.getByLabel("Window (seconds)")).toHaveValue("60");
  await add.click();
  await paths.last().fill("/api");
  await save.click();
  await expect(
    page.getByText(/Each path and match type can appear only once/),
  ).toBeVisible();
  expect(state.writes).toHaveLength(0);
  await remove.last().click();
  await page.getByLabel("Match", { exact: true }).selectOption("subtree");
  await page.getByLabel("Requests", { exact: true }).fill("12");
  await page.getByLabel("Window (seconds)").fill("30");
  await save.click();
  await expect.poll(() => state.writes.length).toBe(1);
  expect(state.writes[0].body.data).toMatchObject({
    rateLimits: [
      { path: "/api", match: "subtree", requests: 12, windowSeconds: 30 },
    ],
  });

  await expect(
    page.getByText("HAProxy rejected the configuration"),
  ).toBeVisible();
  await page.getByRole("button", { name: "Edit route", exact: true }).click();
  await expect(paths).toHaveValue("/api");
  await expect(page.getByLabel("Match", { exact: true })).toHaveValue(
    "subtree",
  );
  await remove.click();
  await save.click();
  await expect.poll(() => state.writes.length).toBe(2);
  expect(state.writes[1].body).toMatchObject({
    version: 1,
    data: { rateLimits: [] },
  });
});
test("an application auth profile can be reused in ordered domain rules", async ({
  page,
}) => {
  const state = await mock(page);
  await page.goto("/applications/app?tab=domains");
  await page.getByRole("button", { name: "Add auth profile" }).click();
  await page.getByLabel("Profile name").fill("Operators");
  await page.getByLabel("Username", { exact: true }).fill("ops");
  await page.getByLabel("Password", { exact: true }).fill("browser-test-only");
  await page.getByRole("button", { name: "Save profile" }).click();
  await expect(page.getByRole("heading", { name: "Operators" })).toBeVisible();
  await page.getByRole("button", { name: "Add route", exact: true }).click();
  await page.getByRole("combobox", { name: "Select connected zone" }).click();
  await page.getByRole("option", { name: "example.com", exact: true }).click();
  await page.getByLabel("Subdomain", { exact: true }).fill("api");
  await page.getByRole("combobox", { name: "Select Compose service" }).click();
  await page.getByRole("option", { name: "web", exact: true }).click();
  await page.getByLabel("Container port", { exact: true }).fill("8080");
  await page.getByRole("combobox", { name: "Ingress IP", exact: true }).click();
  await page.getByRole("option", { name: "192.0.2.10", exact: true }).click();

  const auth = page.getByRole("group", { name: "HTTP Basic Auth" });
  const add = auth.getByRole("button", { name: "Add auth rule" });
  await add.click();
  await auth.getByLabel("Path", { exact: true }).fill("/admin");
  await auth.getByLabel("Match", { exact: true }).selectOption("subtree");
  await add.click();
  await auth
    .getByLabel("Path", { exact: true })
    .last()
    .fill("^/admin/reports(/|$)");
  await auth.getByLabel("Match", { exact: true }).last().selectOption("regex");
  await auth.getByRole("button", { name: "Move auth rule 2 up" }).click();
  await page.getByRole("button", { name: "Save route" }).click();
  await expect.poll(() => state.writes.length).toBe(1);
  const profileId = "10a650dc-9ba7-4e31-9845-72d0641c19b2";
  expect(state.writes[0].body.data).toMatchObject({
    authRules: [
      { path: "^/admin/reports(/|$)", match: "regex", profileId },
      { path: "/admin", match: "subtree", profileId },
    ],
  });
});

test("application networking saves per-service settings and hides admin port controls from operators", async ({
  page,
}, info) => {
  const state = await mock(page, false);
  await page.goto("/applications/app");
  await page.getByRole("tab", { name: "networking", exact: true }).click();
  await expect(
    page.getByText(/Compose port publishing is ignored for/),
  ).toBeVisible();
  const card = page.locator('[data-slot="card"]').filter({
    has: page.getByRole("heading", { name: "web", exact: true }),
  });
  await card
    .getByLabel("Container hostname", { exact: true })
    .fill("api-internal");
  await card
    .getByRole("button", { name: "Connect network", exact: true })
    .click();
  await card.getByRole("combobox", { name: "Network for web" }).click();
  await page.getByRole("option", { name: "shared", exact: true }).click();
  await card
    .getByLabel("Fixed IPv4 (optional)", { exact: true })
    .fill("172.25.0.10");
  await page
    .getByRole("button", { name: "Save networking", exact: true })
    .click();
  await expect.poll(() => state.writes.length).toBe(1);
  expect(jsonObject(state.writes[0].body.services).web).toEqual({
    hostname: "api-internal",
    connections: [{ networkId: "shared", ipv4: "172.25.0.10" }],
  });
  await expect(
    page.getByRole("heading", { name: "Published ports", exact: true }),
  ).toHaveCount(0);
  await page.screenshot({
    path: info.outputPath("app-networks.png"),
    fullPage: true,
  });
  await expect(
    page.getByRole("link", { name: "PR previews", exact: true }),
  ).toHaveCount(0);
});

test("configuration navigation can be cancelled and retried without losing a draft", async ({
  page,
}) => {
  await mock(page);
  await page.goto("/applications/app?tab=networking");
  const hostname = page
    .getByLabel("Container hostname", { exact: true })
    .first();
  await hostname.fill("unsaved-host");
  await page.getByRole("button", { name: "Configure", exact: true }).click();
  const confirm = page.getByRole("dialog", {
    name: "Discard unsaved changes?",
  });
  await confirm.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(hostname).toHaveValue("unsaved-host");
  await page.getByRole("button", { name: "Configure", exact: true }).click();
  await confirm.getByRole("button", { name: "Confirm", exact: true }).click();
  await expect(page).toHaveURL(/configure\/application\/app/);
});

test("application preview settings have deep links and retain wildcard settings when disabled", async ({
  page,
}) => {
  const state = await mock(page);
  await page.goto("/applications/app?tab=previews");
  await expect(
    page.getByText("Pull request previews", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "PR previews", exact: true }),
  ).toHaveCount(0);
  await page
    .getByRole("switch", { name: "Enable PR previews", exact: true })
    .click();
  await page
    .getByRole("combobox", { name: "Preview routing", exact: true })
    .click();
  await page
    .getByRole("option", { name: "Explicit service and port", exact: true })
    .click();
  await page.getByLabel("Preview port", { exact: true }).fill("8080");
  await page
    .getByRole("combobox", { name: "Preview ingress IP", exact: true })
    .click();
  await page.getByRole("option", { name: "192.0.2.10", exact: true }).click();
  await page.getByRole("combobox", { name: "Preview connected zone" }).click();
  await expect(page.getByRole("option", { name: "other.example" })).toHaveCount(
    0,
  );
  await page.getByRole("option", { name: "example.com", exact: true }).click();
  await expect(
    page.getByText("Allowed wildcards: *.preview.example.com"),
  ).toBeVisible();
  await page
    .getByLabel("Preview wildcard domain", { exact: true })
    .fill("*.preview.example.com");
  await page.getByRole("button", { name: "Save preview settings" }).click();
  await expect
    .poll(() => jsonObject(state.writes.at(-1)?.body.data).previews)
    .toBe(true);
  expect(state.writes.at(-1)?.body.data).toMatchObject({
    previewDomain: "*.preview.example.com",
    previewZoneId: "zone",
  });
  await page
    .getByRole("switch", { name: "Enable PR previews", exact: true })
    .click();
  await page.getByRole("button", { name: "Save preview settings" }).click();
  await expect
    .poll(() => jsonObject(state.writes.at(-1)?.body.data).previews)
    .toBe(false);
  expect(jsonObject(state.writes.at(-1)?.body.data).previewDomain).toBe(
    "*.preview.example.com",
  );
  await page.getByRole("tab", { name: "networking", exact: true }).click();
  await expect(page).toHaveURL(/tab=networking/);
});

test("new DNS providers require a successful test of the current credentials", async ({
  page,
}) => {
  const state = await mock(page);
  const probes: Record<string, unknown>[] = [];
  await page.route("**/api/v1/dns/test", async (route) => {
    const body = route.request().postDataJSON();
    probes.push(body);
    if (body.token === "invalid")
      return route.fulfill({
        status: 502,
        json: { error: "DNS provider test failed" },
      });
    return route.fulfill({ json: { ok: true } });
  });
  await page.goto("/configure/dns/new?return=/integrations");
  await page.getByLabel("Name", { exact: true }).fill("My DNS");
  const save = page.getByRole("button", { name: "Save provider", exact: true });
  const probe = page.getByRole("button", {
    name: "Test provider",
    exact: true,
  });
  await expect(save).toBeDisabled();
  await expect(probe).toBeDisabled();
  await page.getByLabel("Provider API token").fill("invalid");
  await probe.click();
  await expect(page.getByRole("alert")).toContainText(
    "DNS provider test failed",
  );
  await expect(save).toBeDisabled();
  await page.getByLabel("Provider API token").fill("valid");
  await probe.click();
  await expect(save).toBeEnabled();
  await page.getByLabel("Provider API token").fill("changed");
  await expect(save).toBeDisabled();
  await probe.click();
  await expect(save).toBeEnabled();
  await page.getByRole("combobox", { name: "Select DNS provider" }).click();
  await page.getByRole("option", { name: "ArvanCloud", exact: true }).click();
  await expect(save).toBeDisabled();
  await probe.click();
  await expect(save).toBeEnabled();
  await save.click();
  await expect.poll(() => state.writes.length).toBe(1);
  expect(probes.at(-1)).toEqual({
    provider: "arvancloud",
    token: "changed",
    proxyId: "",
  });
  expect(jsonObject(state.writes[0].body.secrets).token).toBe("changed");
});

test("Git integration cards hide webhook URLs and copy buttons", async ({
  page,
}) => {
  await mock(page);
  await page.goto("/integrations");
  await expect(
    page.getByRole("main").getByText("git", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Copy webhook URL" }),
  ).toHaveCount(0);
  await expect(page.getByText(/api\/v1\/hooks/)).toHaveCount(0);
});
