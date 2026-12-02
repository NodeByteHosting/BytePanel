// Fixed identifiers for the records demo mode creates, so it can find and
// remove exactly those records when it is turned off. Safe to import from
// client components.

export const DEMO_USER_ID = "demouser";
export const DEMO_EMAIL = "demo@bytepanel.cloud";
export const DEMO_PASSWORD = "demo123";
export const DEMO_NAME = "Demo User";

export const DEMO_LOCATION_ID = "demo-location";
export const DEMO_LOCATION_SHORT = "demo-mode";
export const DEMO_NODE_ID = "demo-node";
export const DEMO_NODE_UUID = "de000000-0000-4000-8000-000000000002";
export const DEMO_NODE_FQDN = "demo.invalid";
export const DEMO_ALLOCATION_ID = "demo-allocation";
export const DEMO_SERVER_ID = "demo-server";
export const DEMO_SERVER_UUID = "de000000-0000-4000-8000-000000000001";

export const DEMO_DISABLED_MESSAGE = "This feature is disabled in demo mode.";

export const isDemoUserId = (id: string | null | undefined): boolean =>
  id === DEMO_USER_ID;

export const isDemoNode = (node: { id: string } | null | undefined): boolean =>
  node?.id === DEMO_NODE_ID;
