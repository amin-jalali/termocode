// The parts of termocode the user turned off (features, owner
// 2026-12-26): the laptop names them in the status topic (features_off)
// and the page hides their views everywhere: the activity bar, the More
// list, the tools grid, the radial menu and the page's own commands.
// Pure: the radial chunk imports it too (it imports no value of the page).

/** PART maps a view (an activity item or a More sub view) to its part. */
export const PART: Readonly<Record<string, string>> = {
  db: "databases",
  containers: "containers",
  services: "containers",
  kube: "kubernetes",
  http: "http",
  workflows: "workflows",
  testing: "testing",
  tests: "testing",
};

/** offParts reads features_off from the status topic's data. */
export function offParts(status: unknown): Set<string> {
  const v = typeof status === "object" && status !== null ? (status as Record<string, unknown>).features_off : undefined;
  return new Set(Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : []);
}

/** viewOff: the view's part is off ("db", "db/main/users", "kube" …). */
export function viewOff(off: ReadonlySet<string>, view: string): boolean {
  const p = PART[view.split("/")[0]];
  return p !== undefined && off.has(p);
}
