// End-to-end check of the M4 exit criterion: the full M3 loop (open a second
// airport, open a route from the hub, put the plane on it, earn money) is
// playable by mouse and by touch, and the map runs at ≥ 30 fps on a
// mid-range-phone profile. Needs web/public/sim.wasm (make wasm).
//
//   npm run test:e2e            (or: make e2e)
import { chromium, devices } from "playwright";
import { createServer } from "vite";

const MIN_FPS = 30;
/** Chrome DevTools CPU throttling: 4× slower approximates a mid-range phone. */
const PHONE_CPU_SLOWDOWN = 4;

const server = await createServer({ root: new URL("..", import.meta.url).pathname, server: { port: 0, host: "127.0.0.1" }, logLevel: "error" });
await server.listen();
const url = server.resolvedUrls?.local[0];
const browser = await chromium.launch();
let failed = false;

function check(ok, msg) {
  console.log(`${ok ? "✓" : "✗"} ${msg}`);
  if (!ok) failed = true;
}

async function newGame(page, name) {
  await page.goto(url);
  await page.getByLabel("Airline name").fill(name, { timeout: 30_000 });
  await page.locator("select").selectOption("GB");
  await page.getByRole("button", { name: "Start" }).click();
  await page.locator(".map svg").waitFor({ timeout: 30_000 });
  await page.locator('.airport[data-iata="LHR"]').waitFor();
}

/**
 * Clicks or taps the centre of an airport's dot. The map hit-tests the nearest
 * airport itself (the dots don't take pointer events), so this exercises it.
 */
async function at(page, iata) {
  const dot = page.locator(`.airport[data-iata="${iata}"]`);
  await dot.waitFor();
  const b = await dot.boundingBox();
  if (!b) throw new Error(`${iata} is not on screen`);
  return [b.x + b.width / 2, b.y + b.height / 2];
}

/** Plays the M3 loop; `pick` clicks or taps an airport on the map. */
async function playLoop(page, pick) {
  await pick("EDI");
  await page.getByRole("button", { name: /Open airport/ }).click();
  await page.locator(".facts").getByText("Your airport, open").waitFor();
  await pick("LHR");
  await page.getByLabel("To").selectOption("EDI");
  await page.getByRole("button", { name: /Open route/ }).click();
  await page.getByRole("heading", { name: /LHR.*EDI|EDI.*LHR/ }).waitFor();
  await page.getByRole("button", { name: /Assign plane/ }).click();
  await page.getByText("Skylark 50 · pl1").waitFor();
  await page.getByRole("button", { name: "4×" }).click();
  await page.waitForFunction(
    () => {
      const row = [...document.querySelectorAll(".facts > div")].find((d) => d.textContent?.startsWith("Ticket revenue today"));
      return row && !/\$0$/.test(row.textContent ?? "");
    },
    undefined,
    { timeout: 30_000 },
  );
}

/** Pause, move the economy fare slider: the forecast must change (M5.4). */
async function priceShiftsForecast(page) {
  await page.getByRole("button", { name: "Pause" }).click().catch(() => {});
  const forecast = page.getByTestId("forecast");
  await forecast.waitFor();
  const before = await forecast.textContent();
  const slider = page.getByTestId("fare-eco");
  const max = await slider.getAttribute("max");
  await slider.fill(max ?? "1");
  await page.waitForFunction((b) => document.querySelector('[data-testid="forecast"]')?.textContent !== b, before, { timeout: 10_000 });
}

/**
 * Missions tab: the board fills at the first day boundary; accepting an offer
 * moves it to the player's missions (M7.5).
 */
async function acceptMission(page) {
  await page.getByRole("button", { name: "4×" }).click();
  await page.locator("nav.tabbar").getByRole("button", { name: "Missions" }).click();
  const board = page.getByTestId("missions-board");
  const accept = board.getByRole("button", { name: /Accept/ }).first();
  await accept.waitFor({ timeout: 60_000 });
  await page.waitForFunction(() => {
    const b = document.querySelector('[data-testid="missions-board"] button');
    return b && !b.hasAttribute("disabled");
  });
  await accept.click();
  await page.getByTestId("missions-active").locator("li").first().waitFor({ timeout: 10_000 });
  await page.getByTestId("news").waitFor({ state: "attached" });
}

/**
 * Finance tab (M8.3): after a few days the cash/net-worth chart and flows
 * show, the first_route milestone is reached, and a loan can be taken.
 */
async function financeAndLoan(page) {
  await page.locator("nav.tabbar").getByRole("button", { name: "Finance" }).click();
  await page.getByTestId("finance-chart").waitFor({ timeout: 60_000 });
  await page.getByTestId("flows").waitFor();
  await page.getByTestId("milestones").locator("li.reached").first().waitFor({ timeout: 30_000 });
  await page.getByRole("button", { name: "1×" }).click().catch(() => {});
  const form = page.getByTestId("loan-form");
  await form.getByRole("spinbutton").fill("500000");
  const borrow = form.getByRole("button", { name: /Borrow/ });
  await page.waitForFunction(() => {
    const b = [...document.querySelectorAll('[data-testid="loan-form"] button')].find((x) => /Borrow/.test(x.textContent ?? ""));
    return b && !b.hasAttribute("disabled");
  }, undefined, { timeout: 10_000 });
  await borrow.click();
  await page.getByTestId("loans").locator("li").first().waitFor({ timeout: 10_000 });
}

async function run(name, options, pick) {
  const ctx = await browser.newContext(options);
  const page = await ctx.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => m.type() === "error" && errors.push(m.text()));
  try {
    await newGame(page, `${name} Air`);
    await playLoop(page, (sel) => pick(page, sel));
    check(true, `${name}: the M3 loop is playable and the route earns ticket revenue`);
    await priceShiftsForecast(page);
    check(true, `${name}: a fare change shifts the route forecast`);
    await acceptMission(page);
    check(true, `${name}: a mission from the board can be accepted`);
    await financeAndLoan(page);
    check(true, `${name}: finance charts and milestones show, and a loan can be taken`);
  } catch (e) {
    check(false, `${name}: ${e.message.split("\n").slice(0, 12).join("\n")}`);
    await page.screenshot({ path: `e2e-${name}.png` }).catch(() => {});
  }
  check(errors.length === 0, `${name}: no console errors${errors.length ? `: ${errors.join(" | ")}` : ""}`);
  return { ctx, page };
}

// Mouse: real pointer events on the SVG.
const desktop = await run("desktop", { viewport: { width: 1366, height: 820 } }, async (page, iata) => {
  const [x, y] = await at(page, iata);
  await page.mouse.click(x, y);
});
await desktop.ctx.close();

// Touch: a phone profile, tapping the map.
const phone = await run("phone", { ...devices["Pixel 7"] }, async (page, iata) => {
  const [x, y] = await at(page, iata);
  await page.touchscreen.tap(x, y);
});

// Frame rate on the phone profile with a throttled CPU, planes flying and the map panning.
{
  const { page, ctx } = phone;
  const cdp = await ctx.newCDPSession(page);
  await cdp.send("Emulation.setCPUThrottlingRate", { rate: PHONE_CPU_SLOWDOWN });
  await page.getByRole("button", { name: "Hide panel" }).click().catch(() => {});
  const box = await page.locator(".map").boundingBox();
  const fpsPromise = page.evaluate(
    () =>
      new Promise((resolve) => {
        let frames = 0;
        const start = performance.now();
        const tick = (now) => {
          frames++;
          if (now - start < 4000) requestAnimationFrame(tick);
          else resolve((frames * 1000) / (now - start));
        };
        requestAnimationFrame(tick);
      }),
  );
  // Drag the map back and forth with touch-like pointer moves while measuring.
  if (box) {
    const cx = box.x + box.width / 2;
    const cy = box.y + box.height / 3;
    for (let i = 0; i < 6; i++) {
      await page.mouse.move(cx, cy);
      await page.mouse.down();
      await page.mouse.move(cx + (i % 2 ? -80 : 80), cy + 30, { steps: 12 });
      await page.mouse.up();
    }
  }
  const fps = await fpsPromise;
  check(fps >= MIN_FPS, `phone (CPU ÷${PHONE_CPU_SLOWDOWN}): ${fps.toFixed(1)} fps while flying and panning (≥ ${MIN_FPS})`);
  await ctx.close();
}

await browser.close();
await server.close();
process.exit(failed ? 1 : 0);
