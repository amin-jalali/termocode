// The microphone's worklet (voicemic.js) for "hi termo": it turns the
// sound of the AudioContext (any rate) into 16 kHz mono 16-bit frames of
// 80 ms and posts each one to voice.js at once. Built alone: a worklet
// file holds no import. Nothing is kept.
declare const sampleRate: number;
declare function registerProcessor(name: string, c: unknown): void;
declare class AudioWorkletProcessor {
  readonly port: MessagePort;
}

const OUT = 1280; // 80 ms at 16 kHz

class Mic extends AudioWorkletProcessor {
  private r = sampleRate / 16000;
  private pos = 0;
  private acc = 0;
  private cnt = 0;
  private buf = new Int16Array(OUT);
  private n = 0;

  process(inputs: Float32Array[][]): boolean {
    const ch = inputs[0]?.[0];
    if (!ch) return true;
    for (const x of ch) {
      // a box filter: the mean of the input samples of one output sample
      this.acc += x;
      this.cnt++;
      if (++this.pos < this.r) continue;
      this.pos -= this.r;
      const v = Math.max(-1, Math.min(1, this.acc / this.cnt));
      this.acc = this.cnt = 0;
      this.buf[this.n++] = v < 0 ? v * 32768 : v * 32767;
      if (this.n === OUT) {
        this.port.postMessage(this.buf.buffer, [this.buf.buffer]);
        this.buf = new Int16Array(OUT);
        this.n = 0;
      }
    }
    return true;
  }
}

registerProcessor("tc-mic", Mic);
