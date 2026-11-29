// "hi termo" (voice.js): the pure parts. wake finds the wake phrase at
// the start of what was heard (English and Persian spellings, as speech
// input writes them), yesNo reads the answer to "Send?", speakText turns
// the AI's markdown into words to say, langOf picks the voice. Pure.

/** ON_KEY keeps "hi termo" on or off in this browser (no secret). */
export const ON_KEY = "termocode.voice";

/** HEAR_MS: after a bare "hi termo" the next words within it are the message. */
export const HEAR_MS = 12_000;

/** MAX_SAY is about how many letters of a reply are said. */
export const MAX_SAY = 1200;

const GREET = new Set(["hi", "hey", "hai", "hay", "high", "های", "هی", "سلام"]);
const NAME = /^(th?erm(o|oh|ou|ow)|ترمو)$/;
const JOINED = /^(hi|hey|hai)th?erm(o|oh|ou|ow)$/;
const HALF = /^th?erm$/;
const O = /^(o|oh)$/;
// Arabic diacritics, the superscript alef and the joiners speech input
// may put in Persian words.
const MARKS = /[ً-ٰٟ‌‍]/g;

/** norm is a word as the matchers read it: lower case, no marks, no
 * punctuation, Arabic yeh and kaf as Persian ones. */
export function norm(w: string): string {
  return w
    .toLowerCase()
    .replace(/ي/g, "ی")
    .replace(/ك/g, "ک")
    .replace(MARKS, "")
    .replace(/[^\p{L}\p{N}]/gu, "");
}

function words(text: string): { raw: string; n: string }[] {
  return text
    .split(/\s+/)
    .map((raw) => ({ raw, n: norm(raw) }))
    .filter((w) => w.n !== "");
}

/** wake finds "hi termo" among the first three words of text; rest is
 * what follows it (the message, "" for a bare "hi termo"). null: no wake
 * phrase there. */
export function wake(text: string): { rest: string } | null {
  const w = words(text);
  for (let i = 0; i < 3 && i < w.length; i++) {
    const a = w[i].n, b = w[i + 1]?.n ?? "", c = w[i + 2]?.n ?? "";
    let end = 0;
    if (JOINED.test(a)) end = i + 1;
    else if (GREET.has(a) && NAME.test(b)) end = i + 2;
    else if (GREET.has(a) && HALF.test(b) && O.test(c)) end = i + 3;
    if (end) {
      const rest = w.slice(end).map((x) => x.raw).join(" ");
      return { rest: rest.replace(/^[\s,.:;!?،؛\-–—]+/, "").trim() };
    }
  }
  return null;
}

const YES = new Set(["yes", "yeah", "yep", "yup", "ok", "okay", "send", "بله", "آره", "بفرست", "باشه"]);
const NO = new Set(["no", "nope", "cancel", "dont", "نه", "نفرست", "لغو"]);

/** yesNo reads a short answer: "yes" sends, "no" cancels, anything else
 * (null) is not an answer. A "no" anywhere in it wins. */
export function yesNo(text: string): "yes" | "no" | null {
  const w = words(text).map((x) => x.n);
  if (w.length === 0 || w.length > 4) return null;
  if (w.some((x) => NO.has(x))) return "no";
  return YES.has(w[0]) ? "yes" : null;
}

/** speakText is markdown as words to say: a code block is "(code)", a
 * link its text, no marks; at most about max letters, cut at a
 * sentence's end. */
export function speakText(md: string, max = MAX_SAY): string {
  let s = md
    .replace(/```[\s\S]*?(```|$)/g, " (code) ")
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/`([^`]*)`/g, "$1")
    .replace(/^[ \t]*(#{1,6}|>|[-*+]|\d+[.)])[ \t]+/gm, "")
    .replace(/(\*\*|__|~~|\*)(?=\S)([\s\S]*?\S)\1/g, "$2")
    .replace(/\s+/g, " ")
    .trim();
  if (s.length <= max) return s;
  const cut = s.slice(0, max);
  let end = -1;
  for (const m of cut.matchAll(/[.!?؟](?=\s|$)/g)) end = (m.index ?? 0) + 1;
  if (end > max / 3) return cut.slice(0, end);
  const sp = cut.lastIndexOf(" ");
  s = sp > 0 ? cut.slice(0, sp) : cut;
  return s + "…";
}

/** langOf is the voice for text: Persian letters say it in Persian. */
export function langOf(text: string): string {
  return /[؀-ۿ]/.test(text) ? "fa-IR" : "en-US";
}
