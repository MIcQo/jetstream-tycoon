import { useEffect, useState } from "preact/hooks";

import type { Command, Quote } from "../game/commands";
import { useStore } from "../game/store";
import { useUi } from "./context";
import { signedMoney } from "./format";

/**
 * Asks the simulation whether a command is possible and what it costs. It is
 * asked again when the command changes, each new game day, and after one of
 * the player's commands has been applied. (Not on every cash change: at 4× that
 * would be several dry runs a second per button. A command that became
 * unaffordable meanwhile is still refused, with its reason, when issued.)
 */
export function useQuote(cmd: Command | undefined): Quote | undefined {
  const { game } = useUi();
  const day = useStore(game.store, (s) => s.view?.day);
  const version = useStore(game.store, (s) => s.version);
  const key = cmd ? JSON.stringify(cmd) : "";
  const [quote, setQuote] = useState<Quote | undefined>();
  useEffect(() => {
    if (!cmd) {
      setQuote(undefined);
      return;
    }
    let live = true;
    game.query({ type: "quote", command: cmd }).then(
      (q) => live && setQuote(q),
      () => live && setQuote(undefined),
    );
    return () => {
      live = false;
    };
    // `key` stands for `cmd`'s contents.
  }, [game, key, day, version]);
  return quote;
}

export interface ActionProps {
  cmd: Command;
  label: string;
  primary?: boolean;
  /** Called after the command was accepted. */
  onDone?: () => void;
}

/** A button for a command, with its exact cost and, if impossible, the reason. */
export function Action({ cmd, label, primary, onDone }: ActionProps) {
  const { t, locale, game } = useUi();
  const quote = useQuote(cmd);
  const [busy, setBusy] = useState(false);
  const cost = quote?.ok && quote.cashDeltaCents !== 0 ? signedMoney(quote.cashDeltaCents, locale) : undefined;
  return (
    <div class="action">
      <button
        type="button"
        class={primary ? "primary" : undefined}
        disabled={!quote?.ok || busy}
        onClick={() => {
          setBusy(true);
          game.command(cmd).then((res) => {
            setBusy(false);
            if (res.ok) onDone?.();
          });
        }}
      >
        {label}
        {cost && <span class={quote && quote.cashDeltaCents < 0 ? "cost" : "gain"}> {cost}</span>}
      </button>
      {quote && !quote.ok && quote.errorKey && <small class="why">{t(quote.errorKey)}</small>}
    </div>
  );
}
