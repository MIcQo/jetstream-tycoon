// Platform adapter interfaces (ADR-0003, TECH_DESIGN §14). UI code depends only on
// these; web and Capacitor (iOS/Android) provide implementations. Capacitor plugins
// may be imported only inside src/platform (enforced by ESLint).

export type PlatformKind = "web" | "ios" | "android";

/** App lifecycle: the game pauses and autosaves when the app goes to the background. */
export interface Lifecycle {
  /** Registers a callback; returns a function that unregisters it. */
  onBackground(cb: () => void): () => void;
  onForeground(cb: () => void): () => void;
}

export type HapticStyle = "light" | "medium" | "heavy";

export interface Haptics {
  impact(style: HapticStyle): Promise<void>;
}

/** Ads (ADR-0018). Rewards are applied as simulation commands, never directly. */
export interface Ads {
  isAvailable(placement: string): boolean;
  showRewarded(placement: string): Promise<{ rewarded: boolean }>;
}

/** Metadata stored next to each save revision (TECH_DESIGN §9). */
export interface SaveMeta {
  saveId: string; // UUIDv7
  revision: number; // 1, 2, 3, ... per save
  tick: number;
  day: number;
  schemaVersion: number;
  contentVersion: string;
  deviceId: string;
  updatedAt: number; // Unix ms
  airlineName: string;
  homeCountry: string;
  cashCents: number;
}

/**
 * Local saves. Each write adds a revision; only the newest `keep` revisions of a
 * save are kept (3 rolling copies, for corruption safety).
 */
export interface SaveStore {
  write(meta: SaveMeta, data: Uint8Array): Promise<void>;
  /** The newest revision of every save, newest save first. */
  list(): Promise<SaveMeta[]>;
  /** Every kept revision of a save, newest first. */
  revisions(saveId: string): Promise<SaveMeta[]>;
  read(saveId: string, revision: number): Promise<Uint8Array | undefined>;
  remove(saveId: string): Promise<void>;
  /** A random ID for this installation, created on first use. */
  deviceId(): Promise<string>;
}

// Declared now, implemented in later milestones:
// - SecureTokens (Keychain / Keystore), SignIn (Apple / Google / email) — M9
// - LocalNotifications, AdMob — M11

export interface Platform {
  kind: PlatformKind;
  lifecycle: Lifecycle;
  haptics: Haptics;
  ads: Ads;
  saves: SaveStore;
}
