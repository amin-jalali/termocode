// joinWords (CMP-48): spoken words join a chat draft. Pure: the page's
// dictation (lib/dictate.ts) and "hi termo" (voice.js) both use it.

/** joinWords adds words to a draft, with a space after a word. */
export function joinWords(draft: string, words: string): string {
  const w = words.replace(/\s+/g, " ").trim();
  if (!w) return draft;
  if (!draft || /\s$/.test(draft)) return draft + w;
  return draft + " " + w;
}
