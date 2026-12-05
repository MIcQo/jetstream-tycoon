// End-to-end check of the M8 exit criteria and status screens:
// - a new player finishes the tutorial in ≤ 10 minutes, following its steps
//   through the UI only;
// - the status banner, the restructuring dialog and the bankrupt screen show
//   for games saved in those states (saves from tools/scriptsave, seeded into
//   the app's own save store).
// Needs web/public/sim.wasm (make wasm) and Go (for the saves).
//
//   npm run test:e2e            (or: make e2e)
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { chromium } from "playwright";
import { createServer } from "vite";

const TUTORIAL_LIMIT_MS = 10 * 60 * 1000;
/** Set E2E_SHOTS=dir to keep screenshots of the status screens. */
const SHOTS = process.env.E2E_SHOTS;
const shot = (page, name) => (SHOTS ? page.screenshot({ path: join(SHOTS, `${name}.png`) }) : Promise.resolve());

const server = await createServer({ root: new URL("..", import.meta.url).pathname, server: { port: 0, host: "127.0.0.1" }, logLevel: "error" });
await server.listen();
const url = server.resolvedUrls?.local[0];
const browser = await chromium.launch();
let failed = false;

function check(ok, msg) {
  console.log(`${ok ? "✓" : "✗"} ${msg}`);
  if (!ok) failed = true;
}

async function at(page, iata) {
  const dot = page.locator(`.airport[data-iata="${iata}"]`);
  await dot.waitFor();
  const b = await dot.boundingBox();
  if (!b) throw new Error(`${iata} is not on screen`);
  return [b.x + b.width / 2, b.y + b.height / 2];
}

async function step(page, title, timeout = 30_000) {
  await page.getByTestId("tutorial").getByRole("heading", { name: title }).waitFor({ timeout });
}

/** Plays the tutorial through the UI, as a new player would. */
async function tutorial() {
  const ctx = await browser.newContext({ viewport: { width: 1366, height: 820 } });
  const page = await ctx.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const start = Date.now();
  try {
    await page.goto(url);
    await page.getByLabel("Airline name").fill("Tutor Air", { timeout: 30_000 });
    await page.locator("select").selectOption("GB");
    await page.getByRole("button", { name: "Start" }).click();
    const card = page.getByTestId("tutorial");
    await step(page, "Welcome aboard");
    await card.getByRole("button", { name: "Next" }).click();

    await step(page, "Open a second airport");
    const [ex, ey] = await at(page, "EDI");
    await page.mouse.click(ex, ey);
    await page.getByRole("button", { name: /Open airport/ }).click();

    await step(page, "Open your first route");
    const [lx, ly] = await at(page, "LHR");
    await page.mouse.click(lx, ly);
    await page.getByLabel("To").selectOption("EDI");
    await page.getByRole("button", { name: /Open route/ }).click();

    await step(page, "Put a plane on it");
    await page.getByRole("button", { name: /Assign plane/ }).click();

    await step(page, "Set the fare");
    await card.getByRole("button", { name: "Next" }).click();

    await step(page, "Let time run");
    await page.getByRole("button", { name: "4×" }).click();

    await step(page, "Your first profitable day", 60_000);
    await step(page, "Fly abroad", 180_000);
    await card.getByRole("button", { name: "Next" }).click();

    await step(page, "Take a mission");
    await page.locator("nav.tabbar").getByRole("button", { name: "Missions" }).click();
    await page.waitForFunction(() => {
      const b = document.querySelector('[data-testid="missions-board"] button');
      return b && !b.hasAttribute("disabled");
    }, undefined, { timeout: 60_000 });
    await page.getByTestId("missions-board").getByRole("button", { name: /Accept/ }).first().click();

    await step(page, "You're ready");
    await card.getByRole("button", { name: "Finish" }).click();
    await card.waitFor({ state: "detached" });
    const ms = Date.now() - start;
    check(ms <= TUTORIAL_LIMIT_MS, `tutorial finished through the UI in ${(ms / 1000).toFixed(0)} s (≤ ${TUTORIAL_LIMIT_MS / 1000} s)`);

    // Replay from Finance brings it back at step 1.
    await page.locator("nav.tabbar").getByRole("button", { name: "Finance" }).click();
    await page.getByRole("button", { name: "Replay tutorial" }).click();
    await step(page, "Welcome aboard");
    await card.getByRole("button", { name: "Skip tutorial" }).click();
    await card.waitFor({ state: "detached" });
    check(true, "the tutorial can be replayed and skipped");
  } catch (e) {
    check(false, `tutorial: ${e.message.split("\n").slice(0, 8).join("\n")}`);
    await page.screenshot({ path: "e2e-tutorial.png" }).catch(() => {});
  }
  check(errors.length === 0, `tutorial: no page errors${errors.length ? `: ${errors.join(" | ")}` : ""}`);
  await ctx.close();
}

/** Writes a save of a golden script after `days` days (tools/scriptsave). */
function scriptSave(script, days) {
  const out = join(mkdtempSync(join(tmpdir(), "jt-e2e-")), `${script}-${days}.jtsv`);
  const root = new URL("../..", import.meta.url).pathname;
  execFileSync("go", ["run", "./tools/scriptsave", "-script", script, "-days", String(days), "-out", out], { cwd: root, stdio: "inherit" });
  return readFileSync(out);
}

/** Opens the app with only the given save in its store; it continues that game. */
async function openSave(bytes, day) {
  const ctx = await browser.newContext({ viewport: { width: 1366, height: 820 } });
  const page = await ctx.newPage();
  await page.goto(url);
  await page.evaluate(
    async ({ data, day }) => {
      const { idbBlobs } = await import("/src/platform/web/idb.ts");
      const { createRollingSaveStore } = await import("/src/platform/saves/rolling.ts");
      const store = createRollingSaveStore(idbBlobs(indexedDB));
      await store.write(
        {
          saveId: "01900000-0000-7000-8000-000000000001",
          revision: 1,
          tick: day * 24,
          day,
          schemaVersion: 0,
          contentVersion: "",
          deviceId: "e2e",
          updatedAt: Date.now() + 60_000,
          airlineName: "Broke Air",
          homeCountry: "GB",
          cashCents: 0,
        },
        new Uint8Array(data),
      );
    },
    { data: [...bytes], day },
  );
  await page.reload();
  return { ctx, page };
}

async function statusScreens() {
  // Day 10: a missed instalment, so DISTRESS: the banner shows.
  {
    const { ctx, page } = await openSave(scriptSave("status_chain", 10), 10);
    try {
      await page.getByTestId("status-banner").getByText(/Distress/).waitFor({ timeout: 30_000 });
      await shot(page, "status-banner");
      check(true, "status banner shows in distress");
    } catch (e) {
      check(false, `banner: ${e.message.split("\n")[0]}`);
      await page.screenshot({ path: "e2e-banner.png" }).catch(() => {});
    }
    await ctx.close();
  }
  // Day 57: the restructuring offer is open; declining it ends the game.
  {
    const { ctx, page } = await openSave(scriptSave("status_chain", 57), 57);
    try {
      const dialog = page.getByTestId("restructure-dialog");
      await dialog.waitFor({ timeout: 30_000 });
      await shot(page, "restructure-dialog");
      check(true, "restructuring dialog shows the offer");
      const decline = dialog.getByRole("button", { name: /Decline/ });
      await page.waitForFunction(() => {
        const b = [...document.querySelectorAll('[data-testid="restructure-dialog"] button')].find((x) => /Decline/.test(x.textContent ?? ""));
        return b && !b.hasAttribute("disabled");
      });
      await decline.click();
      await page.getByTestId("bankrupt-screen").waitFor({ timeout: 10_000 });
      await shot(page, "bankrupt-screen");
      check(true, "declining shows the bankrupt screen");
      await page.getByTestId("bankrupt-screen").getByRole("button", { name: "New game" }).click();
      await page.getByLabel("Airline name").waitFor({ timeout: 10_000 });
      check(true, "a new game can be started from the bankrupt screen");
    } catch (e) {
      check(false, `restructuring: ${e.message.split("\n")[0]}`);
      await page.screenshot({ path: "e2e-restructure.png" }).catch(() => {});
    }
    await ctx.close();
  }
}

await tutorial();
await statusScreens();
await browser.close();
await server.close();
process.exit(failed ? 1 : 0);
