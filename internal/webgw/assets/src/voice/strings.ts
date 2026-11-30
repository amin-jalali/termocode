// The words of "hi termo" (voice.js): the voice wake on the page. They
// ship in voice.js; strings.fa.ts has their Persian texts, which voice.js
// reads from strings-fa.js (the page's own copy) when the page is Persian.
// Pure.
export const VS = {
  "voice.on": "Hi termo is on. Say “hi termo”, then your message.",
  "voice.on_body": "This device sends its microphone to your laptop, and the laptop turns speech into text. Nothing is saved. Nothing goes to the AI until you say yes.",
  "voice.off": "Hi termo is off.",
  "voice.mark": "hi termo listens",
  "voice.hear": "Listening… say your message.",
  "voice.ask": "Send?",
  "voice.ask_hint": "Say yes or no. Enter sends, Esc cancels.",
  "voice.send": "Send it",
  "voice.cancel": "Keep it",
  "voice.kept": "Not sent. The words stay in the chat box.",
  "voice.no_chat": "Open a chat first.",
  "voice.cant": "Cannot send now. The words stay in the chat box.",
  "voice.denied": "The microphone is blocked. Allow it, then turn hi termo on.",
  "voice.unsupported": "This browser cannot use the microphone here.",
  "voice.busy": "Hi termo is in use on another device.",
  "voice.stopped": "Listening stopped: {why}",
} as const;

export type VoiceKey = keyof typeof VS;
