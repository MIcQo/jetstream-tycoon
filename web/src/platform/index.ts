import { App } from "@capacitor/app";
import { Capacitor } from "@capacitor/core";
import { Filesystem } from "@capacitor/filesystem";

import { filesystemBlobs } from "./capacitor/filesystem";
import { createCapacitorLifecycle } from "./capacitor/lifecycle";
import { createRollingSaveStore, memoryBlobs } from "./saves/rolling";
import type { Platform, PlatformKind } from "./types";
import { idbBlobs } from "./web/idb";
import { createWebLifecycle } from "./web/lifecycle";
import { webAds, webHaptics } from "./web/stubs";

export type { Platform, PlatformKind, SaveMeta, SaveStore } from "./types";

/** Maps Capacitor's platform name to ours; anything unknown is treated as web. */
export function toPlatformKind(name: string): PlatformKind {
  return name === "ios" || name === "android" ? name : "web";
}

/** Creates the adapters for the platform the app is running on. */
export function createPlatform(): Platform {
  const kind = toPlatformKind(Capacitor.getPlatform());
  const lifecycle = kind === "web" ? createWebLifecycle(document) : createCapacitorLifecycle(App);
  // Web saves use IndexedDB (in memory if it is unavailable, e.g. some private
  // modes); iOS/Android use files in the app data directory.
  const blobs =
    kind !== "web" ? filesystemBlobs(Filesystem) : typeof indexedDB === "undefined" ? memoryBlobs() : idbBlobs(indexedDB);
  // Native haptics and AdMob arrive with their milestones; until then the web stubs apply.
  return { kind, lifecycle, haptics: webHaptics, ads: webAds, saves: createRollingSaveStore(blobs) };
}
