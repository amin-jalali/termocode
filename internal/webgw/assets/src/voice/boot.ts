// Starts "hi termo" (voice.js) when it is wanted, before app.js runs:
// applayout.ts (the laptop's page) and relay/main.ts (the relay's page)
// import this file, so app.js and its budget do not grow. voice.js loads
// with this file's one dynamic import only when "hi termo" was on last
// time in this browser, or when the user turns it on: the ✦ menu's "hi
// termo" and the workbench's command send a "termocode-voice" event
// (TOGGLE), which needs no value of the page.
//
// voice.js streams the microphone to the laptop on the page's own
// socket (one socket, one sign-in). This file notes that socket as
// the page opens it: it wraps the socket class, after relay.js's own wrap
// (so the relay's tunnel socket is noted too), and keeps the last one of the
// termocode.v2 subprotocol. app.js and its link do not change.
import type * as Voice from "./main";
import { ON_KEY } from "./wake";

/** TOGGLE is the event that turns "hi termo" on or off. */
export const TOGGLE = "termocode-voice";

let sock: WebSocket | null = null;
queueMicrotask(() => {
  const W = globalThis.WebSocket;
  globalThis.WebSocket = new Proxy(W, {
    construct(t, a: [string | URL, (string | string[])?]) {
      const s = new t(a[0], a[1]);
      if ([a[1]].flat().includes("termocode.v2")) sock = s;
      return s;
    },
  });
});
const page = (): WebSocket | null => sock;

let p: Promise<typeof Voice> | null = null;
const load = (): Promise<typeof Voice> =>
  (p ??= import("/assets/voice.js").catch((e: unknown) => {
    p = null;
    throw e;
  }));

function wasOn(): boolean {
  try {
    return localStorage.getItem(ON_KEY) === "on";
  } catch {
    return false; // private mode: off
  }
}

addEventListener(TOGGLE, () => void load().then((m) => m.toggle(page), () => undefined));
if (wasOn()) void load().then((m) => m.resume(page), () => undefined);
