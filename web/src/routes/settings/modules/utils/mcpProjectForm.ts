export function readMcpProjectForm(data: FormData) {
  const permissions: Record<string, string[]> = {};
  for (const entry of data.getAll("projectPermission")) {
    if (typeof entry !== "string") continue;
    const [project, permission] = entry.split(":");
    if (project && permission) (permissions[project] ??= []).push(permission);
  }
  return {
    projectIds: data.getAll("projectIds"),
    projectPermissions: Object.keys(permissions).length
      ? permissions
      : undefined,
  };
}
