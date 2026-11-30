// "hi termo" with the laptop's engine (owner 2026-11-30): the page sends
// its microphone over its own WebSocket to the laptop, whose s2t hears
// "hi termo" and the words, and reads the reply aloud; the sound comes
// back on the same socket. The binary frames (internal/webgw/
// voice_stream.go): out 0x01 16 kHz s16le sound, 0x02 a gap of silence
// (uint16 ms), 0x10 control JSON; in 0x81 an event JSON, 0x82 24 kHz
// s16le sound. The page's link (app.js) never sees them: it reads text
// frames only.

/** Ev is one event of the laptop. */
export interface Ev {
  type: string;
  text?: string;
  message?: string;
  code?: string;
}

const AUDIO = 1, GAP = 2, CTL = 16, EVENT = 0x81, SOUND = 0x82;
/** QUIET: a frame this quiet (RMS of 16-bit) is silence; HANG frames of
 * it after sound are still sent whole (the end of a word). */
const QUIET = 120;
const HANG = 4;

/** Stats count the frames sent and the sound played, and when the mic
 * opened and each event came (for the tests: window.__voiceStats). */
export const stats = { sound: 0, gaps: 0, bytes: 0, played: 0, t0: 0, open: false, ev: [] as [string, number][] };

export interface Laptop {
  /** start opens the microphone and asks the laptop to listen. */
  start(lang: string): Promise<void>;
  /** stop closes the microphone and stops the laptop's program. */
  stop(): void;
  speak(text: string, lang: string): void;
  /** hush stops the reading here and on the laptop. */
  hush(): void;
  /** live: the microphone is open on an open socket. */
  live(): boolean;
}

function rms(a: Int16Array): number {
  let s = 0;
  for (const x of a) s += x * x;
  return Math.sqrt(s / a.length);
}

/** laptop talks to the laptop over sock(); on hears its events; ended
 * says the socket or the microphone went away (why: an error name). */
export function laptop(sock: () => WebSocket | null, on: (e: Ev) => void, ended: (why: string) => void): Laptop {
  let ws: WebSocket | null = null;
  let ctx: AudioContext | null = null;
  let mic: MediaStream | null = null;
  let node: AudioWorkletNode | null = null;
  let quiet = 0;
  let gapMs = 0;
  let playAt = 0;
  const playing = new Set<AudioBufferSourceNode>();

  const out = (kind: number, body: Uint8Array): void => {
    if (!ws || ws.readyState !== 1) return;
    const b = new Uint8Array(body.length + 1);
    b[0] = kind;
    b.set(body, 1);
    ws.send(b);
  };
  const ctl = (m: object): void => out(CTL, new TextEncoder().encode(JSON.stringify(m)));
  const flushGap = (): void => {
    if (!gapMs) return;
    out(GAP, new Uint8Array([gapMs & 255, gapMs >> 8]));
    stats.gaps++;
    gapMs = 0;
  };

  const frame = (pcm: Int16Array): void => {
    if (rms(pcm) < QUIET && ++quiet > HANG) {
      // silence as a gap: 3 bytes, not 2561 (the laptop fills in zeros)
      gapMs += 80;
      if (gapMs >= 800) flushGap();
      return;
    }
    if (rms(pcm) >= QUIET) quiet = 0;
    flushGap();
    out(AUDIO, new Uint8Array(pcm.buffer));
    stats.sound++;
    stats.bytes += pcm.byteLength;
  };

  const hushHere = (): void => {
    for (const s of playing) s.stop();
    playing.clear();
    playAt = 0;
  };

  const play = (b: ArrayBuffer): void => {
    if (!ctx || b.byteLength < 3) return;
    const pcm = new Int16Array(b.slice(1, 1 + ((b.byteLength - 1) & ~1)));
    const buf = ctx.createBuffer(1, pcm.length, 24000);
    const ch = buf.getChannelData(0);
    for (let i = 0; i < pcm.length; i++) ch[i] = pcm[i] / 32768;
    const src = ctx.createBufferSource();
    src.buffer = buf;
    src.connect(ctx.destination);
    playAt = Math.max(playAt, ctx.currentTime + 0.05);
    src.start(playAt);
    playAt += buf.duration;
    playing.add(src);
    stats.played++;
    src.onended = () => playing.delete(src);
  };

  const onMsg = (e: MessageEvent): void => {
    const d: unknown = e.data;
    if (!(d instanceof ArrayBuffer) || d.byteLength < 1) return;
    const kind = new Uint8Array(d)[0];
    if (kind === SOUND) return play(d);
    if (kind !== EVENT) return;
    let ev: Ev;
    try {
      ev = JSON.parse(new TextDecoder().decode(new Uint8Array(d, 1))) as Ev;
    } catch {
      return;
    }
    if (ev.type === "interrupt" || ev.type === "wake") hushHere();
    if (stats.ev.length < 64) stats.ev.push([ev.type, performance.now()]);
    on(ev);
  };

  const close = (): void => {
    if (ws) {
      ws.removeEventListener("message", onMsg);
      ws.removeEventListener("close", onClose);
    }
    ws = null;
    node?.port.close();
    node?.disconnect();
    node = null;
    for (const t of mic?.getTracks() ?? []) t.stop();
    mic = null;
    stats.open = false;
    hushHere();
  };
  function onClose(): void {
    close();
    ended("socket");
  }

  return {
    async start(lang) {
      close();
      const s = sock();
      if (!s || s.readyState !== 1) return ended("socket");
      try {
        mic = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
        if (!ctx) {
          try {
            ctx = new AudioContext({ sampleRate: 16000 });
          } catch {
            ctx = new AudioContext(); // the worklet brings any rate to 16 kHz
          }
          await ctx.audioWorklet.addModule("/assets/voicemic.js");
        }
        if (ctx.state === "suspended") await ctx.resume();
      } catch (e) {
        close();
        return ended(e instanceof DOMException && e.name === "NotAllowedError" ? "denied" : "nomic");
      }
      if (sock() !== s || s.readyState !== 1 || !mic) return close();
      ws = s;
      ws.binaryType = "arraybuffer";
      ws.addEventListener("message", onMsg);
      ws.addEventListener("close", onClose);
      quiet = gapMs = 0;
      node = new AudioWorkletNode(ctx, "tc-mic", { numberOfOutputs: 0 });
      node.port.onmessage = (m: MessageEvent) => frame(new Int16Array(m.data as ArrayBuffer));
      ctx.createMediaStreamSource(mic).connect(node);
      stats.t0 = performance.now();
      stats.open = true;
      ctl({ op: "start", lang });
    },
    stop() {
      ctl({ op: "stop" });
      close();
    },
    speak(text, lang) {
      ctl({ op: "speak", text, lang });
    },
    hush() {
      hushHere();
      ctl({ op: "hush" });
    },
    live: () => ws !== null && ws.readyState === 1,
  };
}
