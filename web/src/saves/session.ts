import type { SaveMeta, SaveStore } from "../platform/types";
import { uuidv7 } from "../platform/saves/uuid";
import type { SimView } from "../worker/protocol";

/**
 * Connects the Worker's save messages to the SaveStore: which save is running,
 * its next revision number, and which rolling copy to try when loading.
 */
export class SaveSession {
  private current: { saveId: string; revision: number } | undefined;
  private candidates: SaveMeta[] = [];
  private loading: { meta: SaveMeta; topRevision: number } | undefined;
  private pendingNew: string | undefined;
  private topRevision = 0;
  private queue: Promise<void> = Promise.resolve();
  private device: Promise<string> | undefined;

  constructor(
    private readonly store: SaveStore,
    private readonly now: () => number = Date.now,
  ) {}

  /** True while a load request is waiting for the Worker's answer. */
  get isLoading(): boolean {
    return this.loading !== undefined;
  }

  /** The bytes of the newest copy of the newest save, or undefined if there is none. */
  async firstLoad(): Promise<Uint8Array | undefined> {
    const latest = (await this.store.list())[0];
    if (latest === undefined) {
      return undefined;
    }
    this.candidates = await this.store.revisions(latest.saveId);
    this.topRevision = this.candidates[0]?.revision ?? 0;
    return this.nextLoad();
  }

  /** After a failed load: the next older copy, or undefined when none is left. */
  async nextLoad(): Promise<Uint8Array | undefined> {
    for (let meta = this.candidates.shift(); meta !== undefined; meta = this.candidates.shift()) {
      const data = await this.store.read(meta.saveId, meta.revision);
      if (data !== undefined) {
        this.loading = { meta, topRevision: this.topRevision };
        return data;
      }
    }
    this.loading = undefined;
    return undefined;
  }

  /** A new game is being requested; it gets a new save ID once it starts. */
  startNew(): void {
    this.loading = undefined;
    this.candidates = [];
    this.pendingNew = uuidv7(this.now());
  }

  /**
   * The Worker sent `init`: the requested load or new game is now running. Until
   * then saves keep going to the previous game, which keeps running if the
   * request fails. After a load, new revisions go above every kept one.
   */
  onInit(): void {
    if (this.loading !== undefined) {
      this.current = { saveId: this.loading.meta.saveId, revision: this.loading.topRevision };
    } else if (this.pendingNew !== undefined) {
      this.current = { saveId: this.pendingNew, revision: 0 };
    }
    this.loading = undefined;
    this.pendingNew = undefined;
    this.candidates = [];
  }

  /** Writes a save as the next revision. Writes run one at a time, in order. */
  persist(view: SimView, data: Uint8Array): Promise<void> {
    const cur = this.current;
    if (cur === undefined) {
      return Promise.resolve();
    }
    cur.revision += 1;
    const revision = cur.revision;
    const write = async () => {
      this.device ??= this.store.deviceId();
      const meta: SaveMeta = {
        saveId: cur.saveId,
        revision,
        tick: view.tick,
        day: view.day,
        schemaVersion: view.schemaVersion ?? 0,
        contentVersion: view.contentVersion ?? "",
        deviceId: await this.device,
        updatedAt: this.now(),
        airlineName: view.airlineName ?? "",
        homeCountry: view.homeCountry ?? "",
        cashCents: view.cashCents,
      };
      await this.store.write(meta, data);
    };
    const run = this.queue.then(write);
    this.queue = run.catch(() => {});
    return run;
  }
}
