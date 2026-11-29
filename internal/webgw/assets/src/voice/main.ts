// "hi termo" (voice.js, owner 2026-11-29): the voice wake on the page.
// Off by default; on, and only while the page is open, the browser's
// continuous speech input (or the termocode app's TermocodeSpeech bridge,
// which comes first where it is) listens for "hi termo". The words after
// it (or, after a bare "hi termo", the next words within 12 s) join the
// open chat's box, as dictation's do, and a bubble over the box asks
// "Send?". Only a yes sends: a spoken yes, Enter or the bubble's Send; a
// no, Esc or Cancel keeps the words in the box. The AI's answer to a
// message sent so is said aloud too; a new "hi termo" or turning it off
// stops the voice. The ✦ button (and the strip's ✦ on a desktop) shows
// the mark while it listens.
//
// Built alone (cmd/webbuild voiceChunk); voice/boot.ts loads it. It
// imports no value of the page: it types into the chat box and presses
// its Send the way the user does (the box's own input and click
// handlers keep the draft, the queue and the errors), reads the answer
// from the chat on screen, and gets its Persian words from the page's
// strings-fa.js. So the page's first files and their budgets stay as
// they are.
import "./voice.css";
import { joinWords } from "../lib/words";
import { VS, type VoiceKey } from "./strings";
import { HEAR_MS, ON_KEY, langOf, speakText, wake, yesNo } from "./wake";

// ── the words ─────────────────────────────────────────────────────────

let fa: Partial<Record<string, string>> | null = null;
const persian = (): boolean => document.documentElement.lang === "fa";

let sheet: Promise<void> | null = null;

/** linkSheet links voice.css once (the mark and the bubble wait for it). */
function linkSheet(): Promise<void> {
  return (sheet ??= new Promise<void>((ok) => {
    const l = document.createElement("link");
    l.rel = "stylesheet";
    l.href = "/assets/voice.css";
    l.onload = l.onerror = () => ok();
    document.head.append(l);
  }));
}

/** prep links voice.css and loads the Persian words when the page is
 * Persian (strings-fa.js is the page's own copy, already loaded then). */
async function prep(): Promise<void> {
  await linkSheet();
  if (!persian() || fa) return;
  try {
    fa = (await import("/assets/strings-fa.js")).FA as Partial<Record<string, string>>;
  } catch {
    // the English words then
  }
}

function tx(k: VoiceKey, why?: string): string {
  const s = (persian() && fa?.[k]) || VS[k];
  return why === undefined ? s : s.replace("{why}", why);
}

// ── the ear: the app's bridge or the browser's speech input ──────────

/** Ear is what listens and speaks. */
export interface Ear {
  /** listen is continuous: each final transcript is one text; end comes
   * once when it stops by itself (err says why; fatal: do not start again). */
  listen(lang: string, text: (t: string) => void, end: (err?: string, fatal?: boolean) => void): void;
  stop(): void;
  say(text: string, lang: string): Promise<void>;
  hush(): void;
}

/** SpeechBridge is the termocode app's speech (Android's page has no
 * speech input nor voice): window.Capacitor.Plugins.TermocodeSpeech. */
export interface SpeechBridge {
  start(o: { lang: string }): Promise<void>;
  stop(): Promise<void>;
  speak(o: { text: string; lang: string }): Promise<void>;
  stopSpeaking(): Promise<void>;
  addListener(ev: "result" | "end", cb: (r: { text?: string; error?: string }) => void): unknown;
}

interface Rec {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  start(): void;
  abort(): void;
  onresult: ((e: { resultIndex: number; results: ArrayLike<ArrayLike<{ transcript: string }> & { isFinal: boolean }> }) => void) | null;
  onerror: ((e: { error: string }) => void) | null;
  onend: (() => void) | null;
}

const why = (e: unknown): string => (e && typeof (e as { message?: unknown }).message === "string" ? (e as { message: string }).message : String(e));

function bridgeEar(b: SpeechBridge): Ear {
  let onText = (_: string): void => undefined;
  let onEnd = (_?: string, __?: boolean): void => undefined;
  b.addListener("result", (r) => r.text && onText(r.text));
  // The app retries by itself: its "network" end is after its retries.
  b.addListener("end", (r) => onEnd(r.error, r.error === "network"));
  return {
    listen(lang, text, end) {
      onText = text;
      onEnd = end;
      b.start({ lang }).catch((e: unknown) => end(why(e)));
    },
    stop() {
      onEnd = () => undefined;
      b.stop().catch(() => undefined);
    },
    say: (text, lang) => b.speak({ text, lang }).catch(() => undefined),
    hush: () => void b.stopSpeaking().catch(() => undefined),
  };
}

function webEar(C: new () => Rec): Ear {
  let r: Rec | null = null;
  const synth = (): SpeechSynthesis | null => (typeof speechSynthesis === "undefined" ? null : speechSynthesis);
  return {
    listen(lang, text, end) {
      const x = new C();
      let err: string | undefined;
      r = x;
      x.lang = lang;
      x.continuous = true;
      x.interimResults = false;
      x.onresult = (e) => {
        for (let i = e.resultIndex; i < e.results.length; i++) {
          const res = e.results[i];
          if (res.isFinal && res.length > 0) text(res[0].transcript);
        }
      };
      x.onerror = (e) => void (err = e.error);
      x.onend = () => {
        if (r !== x) return;
        r = null;
        end(err);
      };
      try {
        x.start();
      } catch (e) {
        r = null;
        end(why(e));
      }
    },
    stop() {
      const x = r;
      r = null;
      x?.abort();
    },
    say(text, lang) {
      const s = synth();
      if (!s || typeof SpeechSynthesisUtterance === "undefined") return Promise.resolve();
      return new Promise((ok) => {
        s.cancel();
        const u = new SpeechSynthesisUtterance(text);
        u.lang = lang;
        u.onend = u.onerror = () => ok();
        s.speak(u);
      });
    },
    hush: () => synth()?.cancel(),
  };
}

/** pickEar prefers the app's bridge, then the browser's speech input. */
function pickEar(): Ear | null {
  const w = window as unknown as { Capacitor?: { Plugins?: { TermocodeSpeech?: SpeechBridge } }; SpeechRecognition?: new () => Rec; webkitSpeechRecognition?: new () => Rec };
  const b = w.Capacitor?.Plugins?.TermocodeSpeech;
  if (b && typeof b.start === "function" && typeof b.addListener === "function") return bridgeEar(b);
  const C = w.SpeechRecognition ?? w.webkitSpeechRecognition;
  return C ? webEar(C) : null;
}

// ── the chat on screen ───────────────────────────────────────────────

const CHAT = '[data-view="chat"]';
const boxNow = (): HTMLTextAreaElement | null => document.querySelector(`${CHAT} .composer textarea`);
const wait = (ms: number) => new Promise((ok) => setTimeout(ok, ms));

/** chatBox is the open chat's box; elsewhere it opens the chat first. */
async function chatBox(): Promise<HTMLTextAreaElement | null> {
  let b = boxNow();
  if (b) return b;
  location.hash = "#/chat";
  for (let i = 0; i < 30 && !(b = boxNow()); i++) await wait(100);
  return b;
}

/** sendButton is the box's Send (or, while the AI answers, "Send after
 * this answer"), when it can send now. */
function sendButton(): HTMLButtonElement | null {
  const c = document.querySelector(`${CHAT} .composer`);
  const b = c?.querySelector<HTMLButtonElement>(".send .btn, .stop .btn:nth-child(2)");
  return b && b.getAttribute("aria-disabled") !== "true" && !b.disabled ? b : null;
}

/** lastIndex is the index of the chat's last message (-1: none). */
function lastIndex(): number {
  let n = -1;
  for (const m of document.querySelectorAll<HTMLElement>(`${CHAT} .msg[data-i]`)) n = Math.max(n, +(m.dataset.i ?? -1));
  return n;
}

/** textOf is an answer's words: a code block reads as one, buttons not at all. */
function textOf(el: Element): string {
  const c = el.cloneNode(true) as Element;
  for (const b of c.querySelectorAll("button")) b.remove();
  for (const p of c.querySelectorAll(".codeblock, pre")) p.replaceWith(document.createTextNode("\n```\n```\n"));
  for (const b of c.querySelectorAll("p, li, h1, h2, h3, h4, h5, h6, blockquote, tr, br, div")) b.append(document.createTextNode("\n"));
  return c.textContent ?? "";
}

// ── the bubble: notes and "Send?" ──────────────────────────────────

let bub: HTMLElement | null = null;
let hideT = 0;

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls: string, text = ""): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  e.className = cls;
  if (text) e.textContent = text;
  return e;
}

/** place puts the bubble just over the chat box (or the tab bar), in its
 * width, and over the ✦ button when that sits on the box: the mark stays
 * in sight. */
function place(): void {
  if (!bub) return;
  const over = boxNow()?.closest(".composer") ?? document.querySelector(".tabbar");
  const r = over?.getBoundingClientRect() ?? { top: innerHeight, left: 0, width: innerWidth };
  let top = r.top;
  const fab = document.querySelector(".rm-fab")?.getBoundingClientRect();
  if (fab && fab.width > 0 && fab.bottom > top - 80 && fab.top < top && fab.left < r.left + r.width) top = fab.top;
  bub.style.bottom = `${Math.max(12, innerHeight - top + 8)}px`;
  bub.style.left = `${r.left + r.width / 2}px`;
  bub.style.maxWidth = `${Math.max(240, Math.min(r.width, innerWidth) - 16)}px`;
}

function show(kind: "note" | "ask", kids: Node[]): HTMLElement {
  clearTimeout(hideT);
  bub?.remove();
  const b = el("div", `voice-bubble voice-${kind}`);
  b.dir = persian() ? "rtl" : "ltr";
  b.setAttribute("role", kind === "ask" ? "group" : "status");
  b.append(...kids);
  document.body.append(b);
  bub = b;
  place();
  return b;
}

function hide(): void {
  clearTimeout(hideT);
  bub?.remove();
  bub = null;
}

function note(title: string, body = ""): void {
  if (phase === "ask") return;
  const kids: Node[] = [el("strong", "voice-title", title)];
  if (body) kids.push(el("p", "voice-body", body));
  show("note", kids);
  hideT = window.setTimeout(hide, body ? 8000 : 4000);
}

function askSend(): void {
  const q = el("p", "voice-q");
  q.append(el("strong", "voice-title", tx("voice.ask")), " ", el("span", "voice-hint", tx("voice.ask_hint")));
  const no = el("button", "btn btn-neutral btn-small", tx("voice.cancel"));
  const yes = el("button", "btn btn-primary btn-small", tx("voice.send"));
  no.type = yes.type = "button";
  no.onclick = cancel;
  yes.onclick = send;
  const acts = el("div", "voice-acts");
  acts.append(no, yes);
  show("ask", [q, acts]).setAttribute("aria-label", tx("voice.ask"));
}

// ── the state ──────────────────────────────────────────────────────

let ear: Ear | null = null;
let on = false;
let phase: "idle" | "hear" | "ask" = "idle";
/** hearing: the ear runs now; next: when to start it again (0: now). */
let hearing = false;
let next = 0;
let backoff = 250;
let started = 0;
let hearT = 0;
let tick = 0;
/** reply: a message went by voice; its answer comes after index after. */
let reply: { after: number; at: number } | null = null;

const DENIED = new Set(["not-allowed", "service-not-allowed", "denied", "audio-capture"]);
/** UNABLE: no speech input on this device (the app's bridge). */
const UNABLE = new Set(["unavailable"]);
const QUIET = new Set(["", "no-speech", "aborted"]);

function save(v: boolean): void {
  try {
    if (v) localStorage.setItem(ON_KEY, "on");
    else localStorage.removeItem(ON_KEY);
  } catch {
    // private mode: it is on for this page only
  }
}

/** mark shows the state on <html data-voice> (voice.css draws it on the
 * ✦ button) and in the button's name. */
function mark(): void {
  const h = document.documentElement;
  if (on) h.dataset.voice = phase;
  else delete h.dataset.voice;
  for (const b of document.querySelectorAll<HTMLElement>(".rm-fab, .strip-item.ai")) {
    const attr = b.classList.contains("rm-fab") ? "aria-label" : "title";
    const base = b.dataset.voiceWas ?? b.getAttribute(attr) ?? "";
    if (on) {
      b.dataset.voiceWas = base;
      b.setAttribute(attr, base ? `${base} · ${tx("voice.mark")}` : tx("voice.mark"));
    } else if (b.dataset.voiceWas !== undefined) {
      if (base) b.setAttribute(attr, base);
      else b.removeAttribute(attr);
      delete b.dataset.voiceWas;
    }
  }
}

function setPhase(p: typeof phase): void {
  phase = p;
  mark();
}

function recLang(): string {
  return persian() ? "fa-IR" : navigator.language || "en-US";
}

function listen(): void {
  if (!ear || !on || hearing || document.hidden || Date.now() < next) return;
  // The chat box's own microphone has the speech input now.
  if (document.querySelector(".composer .mic .is-pressed")) return;
  hearing = true;
  started = Date.now();
  ear.listen(recLang(), heard, ended);
}

function ended(err?: string, fatal = false): void {
  hearing = false;
  if (!on) return;
  const e = err ?? "";
  if (DENIED.has(e) || UNABLE.has(e) || fatal) {
    turnOff();
    note(DENIED.has(e) ? tx("voice.denied") : tx("voice.stopped", e));
    return;
  }
  if (!QUIET.has(e)) note(tx("voice.stopped", e));
  // A start that ends at once waits longer each time (up to 8 s).
  backoff = Date.now() - started < 1500 ? Math.min(backoff * 2, 8000) : 250;
  next = Date.now() + backoff;
}

function heard(text: string): void {
  if (!on) return;
  backoff = 250;
  const w = wake(text);
  if (w) {
    ear?.hush();
    reply = null;
    clearTimeout(hearT);
    if (phase === "ask") hide();
    if (w.rest) return void put(w.rest);
    setPhase("hear");
    note(tx("voice.hear"));
    hearT = window.setTimeout(() => {
      if (phase !== "hear") return;
      setPhase("idle");
      hide();
    }, HEAR_MS);
    return;
  }
  if (phase === "hear") {
    clearTimeout(hearT);
    void put(text);
  } else if (phase === "ask") {
    const a = yesNo(text);
    if (a === "yes") send();
    else if (a === "no") cancel();
  }
}

/** put adds words to the open chat's box and asks "Send?". */
async function put(words: string): Promise<void> {
  setPhase("idle");
  const box = await chatBox();
  if (!on) return;
  if (!box) return note(tx("voice.no_chat"));
  box.value = joinWords(box.value, words);
  box.dispatchEvent(new Event("input", { bubbles: true }));
  setPhase("ask");
  askSend();
}

function send(): void {
  if (phase !== "ask") return;
  const b = sendButton();
  setPhase("idle");
  hide();
  if (!b) return note(tx("voice.cant"));
  reply = { after: lastIndex(), at: Date.now() };
  b.click();
}

function cancel(): void {
  if (phase !== "ask") return;
  setPhase("idle");
  hide();
  note(tx("voice.kept"));
}

/** answer says the AI's answer to the message sent by voice, once it is
 * whole: a new message after it, no cursor, the AI not busy. */
function answer(): void {
  if (!reply) return;
  if (Date.now() - reply.at > 10 * 60_000) return void (reply = null);
  const view = document.querySelector(CHAT);
  if (!view || view.querySelector(".composer .stop")) return;
  const ai = [...view.querySelectorAll<HTMLElement>(".msg-ai[data-i]")].filter((m) => +(m.dataset.i ?? -1) > reply!.after);
  const last = ai[ai.length - 1];
  if (!last || last.querySelector(".cursor")) return;
  reply = null;
  const text = speakText(textOf(last.querySelector(".msg-body") ?? last));
  if (text) void ear?.say(text, langOf(text));
}

function onKey(e: KeyboardEvent): void {
  if (phase !== "ask") return;
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    e.stopImmediatePropagation();
    send();
  } else if (e.key === "Escape") {
    e.preventDefault();
    e.stopImmediatePropagation();
    cancel();
  }
}

function onVis(): void {
  if (!document.hidden) return listen();
  ear?.stop();
  ear?.hush();
  hearing = false;
}

/** pulse runs twice a second while on: it starts the ear again after an
 * end, keeps the mark on a ✦ drawn later, moves the bubble with the box
 * and says a whole answer. */
function pulse(): void {
  listen();
  mark();
  place();
  answer();
}

function turnOn(user: boolean): void {
  ear ??= pickEar();
  if (!ear) {
    save(false);
    return note(tx("voice.unsupported"));
  }
  on = true;
  save(true);
  next = 0;
  backoff = 250;
  setPhase("idle");
  addEventListener("keydown", onKey, true);
  document.addEventListener("visibilitychange", onVis);
  tick = window.setInterval(pulse, 500);
  if (user) note(tx("voice.on"), tx("voice.on_body"));
  listen();
}

function turnOff(): void {
  on = false;
  save(false);
  clearTimeout(hearT);
  clearInterval(tick);
  removeEventListener("keydown", onKey, true);
  document.removeEventListener("visibilitychange", onVis);
  ear?.stop();
  ear?.hush();
  hearing = false;
  reply = null;
  if (phase === "ask") hide();
  setPhase("idle");
}

/** toggle turns "hi termo" on or off (the ✦ menu, the command). */
export async function toggle(): Promise<void> {
  await prep();
  if (!on) return turnOn(true);
  turnOff();
  note(tx("voice.off"));
}

/** resume turns it on again at load when it was on last time. */
export async function resume(): Promise<void> {
  await prep();
  if (!on) turnOn(false);
}
