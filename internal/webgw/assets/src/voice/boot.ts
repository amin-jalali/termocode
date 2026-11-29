// Starts "hi termo" (voice.js) when it is wanted, before app.js runs:
// applayout.ts (the laptop's page) and relay/main.ts (the relay's page)
// import this file, so app.js and its budget do not grow. voice.js loads
// with this file's one dynamic import only when "hi termo" was on last
// time in this browser, or when the user turns it on: the ✦ menu's "hi
// termo" and the workbench's command send a "termocode-voice" event
// (TOGGLE), which needs no value of the page.
import type * as Voice from "./main";
import { ON_KEY } from "./wake";

/** TOGGLE is the event that turns "hi termo" on or off. */
export const TOGGLE = "termocode-voice";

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

addEventListener(TOGGLE, () => void load().then((m) => m.toggle(), () => undefined));
if (wasOn()) void load().then((m) => m.resume(), () => undefined);
