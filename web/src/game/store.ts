import { useEffect, useRef, useState } from "preact/hooks";

/** A minimal observable store: get, patch and subscribe. */
export class Store<T extends object> {
  private listeners = new Set<() => void>();

  constructor(private state: T) {}

  get(): T {
    return this.state;
  }

  set(patch: Partial<T>): void {
    this.state = { ...this.state, ...patch };
    for (const l of [...this.listeners]) l();
  }

  subscribe(listener: () => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }
}

/**
 * Re-renders the component when the selected part of the store changes (by ===).
 * The latest `select` is always used, so it may depend on props.
 */
export function useStore<T extends object, S>(store: Store<T>, select: (s: T) => S): S {
  const selectRef = useRef(select);
  selectRef.current = select;
  const [, force] = useState(0);
  const last = useRef<S>(select(store.get()));
  last.current = select(store.get());
  useEffect(
    () =>
      store.subscribe(() => {
        const next = selectRef.current(store.get());
        if (next !== last.current) {
          last.current = next;
          force((n) => n + 1);
        }
      }),
    [store],
  );
  return last.current;
}
