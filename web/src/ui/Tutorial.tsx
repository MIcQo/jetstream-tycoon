import { useEffect } from "preact/hooks";

import { player, tutorialState } from "../game/entities";
import { useStore } from "../game/store";
import { useUi } from "./context";

/** The class that marks the element a tutorial step points at (styles.css). */
const TARGET = "tutorial-target";

/**
 * The tutorial card (content/tutorial.yaml, M8.4): the current step's text,
 * Next for steps that wait for the player, and Skip. The step's highlight
 * names a `data-tutorial` element, which is outlined while the step runs.
 */
export function TutorialCard({ onHighlight }: { onHighlight?: (id: string) => void }) {
  const { t, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const catalog = useStore(game.store, (s) => s.catalog);
  const steps = catalog?.tutorial ?? [];
  const tu = tutorialState(world);
  const status = player(world)?.status;
  // Hidden while a restructuring offer or the bankrupt screen is open.
  const blocked = status === "restructuring" || status === "bankrupt";
  const step = tu?.active && !blocked ? steps[tu.step] : undefined;
  const highlight = step?.highlight;

  useEffect(() => {
    if (!highlight) return;
    onHighlight?.(highlight);
    const els = [...document.querySelectorAll(`[data-tutorial="${highlight}"]`)];
    for (const el of els) el.classList.add(TARGET);
    return () => {
      for (const el of els) el.classList.remove(TARGET);
    };
  }, [highlight]);

  if (!step || !tu) return null;
  const manual = !step.completeWhen;
  return (
    <section class="tutorial" role="dialog" aria-labelledby="tutorial-title" aria-live="polite" data-testid="tutorial">
      <small class="muted">{t("tutorial.progress", { step: tu.step + 1, total: steps.length })}</small>
      <h2 id="tutorial-title">{t(`tutorial.${step.id}.title`)}</h2>
      <p>{t(`tutorial.${step.id}.body`)}</p>
      <div class="tutorial-actions">
        {manual ? (
          <button type="button" class="primary" onClick={() => void game.command({ type: "tutorial", action: "next" })}>
            {t(tu.step + 1 === steps.length ? "tutorial.finish" : "tutorial.next")}
          </button>
        ) : (
          <small class="hint">{t("tutorial.waiting")}</small>
        )}
        {tu.step + 1 < steps.length && (
          <button type="button" class="link" onClick={() => void game.command({ type: "tutorial", action: "skip" })}>
            {t("tutorial.skip")}
          </button>
        )}
      </div>
    </section>
  );
}
