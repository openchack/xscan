// Captures the dashboard demo frames from a live xscan-controller and the
// docs preview, over the Chrome DevTools protocol. Usage:
//   node shots.mjs <dashboard-url> <docs-page-url> <out-dir>
import { spawn } from "node:child_process";
import { writeFileSync, mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const [dashURL, docURL, outDir] = process.argv.slice(2);
const W = 1280, H = 720;
const chrome = spawn("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", [
  "--headless=new", "--disable-gpu", "--hide-scrollbars", "--remote-debugging-port=9333",
  `--user-data-dir=${mkdtempSync(join(tmpdir(), "cdp-"))}`, `--window-size=${W},${H}`, "about:blank",
], { stdio: "ignore" });

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let ws, id = 0;
const pending = new Map();
function send(method, params = {}) {
  return new Promise((resolve, reject) => {
    const n = ++id;
    pending.set(n, { resolve, reject });
    ws.send(JSON.stringify({ id: n, method, params }));
  });
}

async function connect() {
  for (let i = 0; i < 50; i++) {
    try {
      const list = await (await fetch("http://127.0.0.1:9333/json")).json();
      const page = list.find((t) => t.type === "page");
      if (page) return page.webSocketDebuggerUrl;
    } catch {}
    await sleep(200);
  }
  throw new Error("chrome did not start");
}

async function shot(name) {
  const { data } = await send("Page.captureScreenshot", { format: "jpeg", quality: 82 });
  writeFileSync(join(outDir, name + ".jpg"), Buffer.from(data, "base64"));
}

async function evaluate(expr) {
  const r = await send("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true });
  if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
  return r.result.value;
}

async function go(url) {
  await send("Page.navigate", { url });
  await sleep(2500);
}

try {
  ws = new WebSocket(await connect());
  await new Promise((r) => ws.addEventListener("open", r));
  ws.addEventListener("message", (ev) => {
    const msg = JSON.parse(ev.data);
    const p = pending.get(msg.id);
    if (p) { pending.delete(msg.id); msg.error ? p.reject(new Error(msg.error.message)) : p.resolve(msg.result); }
  });
  await send("Page.enable");
  await send("Runtime.enable");
  await send("Emulation.setDeviceMetricsOverride", { width: W, height: H, deviceScaleFactor: 1, mobile: false });
  await send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: "dark" }] });

  // 1. The dashboard as the controller serves it.
  await go(dashURL);
  await shot("1-dashboard");
  const ack = await evaluate(`(() => { const r = document.getElementById("filterHideAck").getBoundingClientRect(); return { x: r.x, y: r.y, w: r.width, h: r.height }; })()`);

  // 2. Hide what the team already accepted.
  await evaluate(`(() => { const c = document.getElementById("filterHideAck"); c.click(); return c.checked; })()`);
  await sleep(500);
  await shot("2-open-findings");

  // Where the orders-db "how to fix" link is, for the pointer animation.
  const box = await evaluate(`(() => {
    const row = [...document.querySelectorAll("tbody tr")].find((tr) => tr.textContent.includes("orders-db"));
    const a = row && row.querySelector("a.fix-link");
    if (!a) return null;
    const r = a.getBoundingClientRect();
    return { x: r.x, y: r.y, w: r.width, h: r.height, href: a.href };
  })()`);
  writeFileSync(join(outDir, "pointer.json"), JSON.stringify({ hideAck: ack, fixLink: box }));

  // 3. The best-practice page the link opens.
  await go(docURL);
  // The fixed top bar covers the heading the anchor scrolls to.
  await evaluate(`window.scrollBy(0, -64)`);
  await sleep(300);
  await shot("3-best-practice");
  console.log(JSON.stringify(box));
} finally {
  chrome.kill();
}
