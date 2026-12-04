import type { TFunction } from "i18next";
import { createContext } from "preact";
import { useContext } from "preact/hooks";

import type { GameSession } from "../game/session";
import type { Selection } from "../game/selection";
import type { Locale } from "../i18n/locale";
import type { WorldData } from "../map/worlddata";

/** What every panel needs: translation, the game, the map data and navigation. */
export interface UiContext {
  t: TFunction;
  locale: Locale;
  game: GameSession;
  data: WorldData;
  select: (s: Selection) => void;
}

export const Ui = createContext<UiContext | undefined>(undefined);

export function useUi(): UiContext {
  const ui = useContext(Ui);
  if (!ui) throw new Error("useUi outside <Ui.Provider>");
  return ui;
}
