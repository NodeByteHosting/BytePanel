import { bytepay } from "./bytepay";
import { gamepanel } from "./gamepanel";
import type { ModuleDefinition } from "./types";

/** Every product the installer offers. Add a new one here. */
export const MODULES: ModuleDefinition[] = [gamepanel, bytepay];

export const findModule = (id: string): ModuleDefinition => {
  const found = MODULES.find((m) => m.id === id);
  if (!found) {
    throw new Error(`Unknown module "${id}"`);
  }
  return found;
};
