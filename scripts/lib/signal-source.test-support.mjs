// A stand-in for the process as the emitter of HUP, INT, and TERM, for tests that must not signal their own runner.

/** @typedef {(signal: NodeJS.Signals) => void} Listener */

/** The listeners it holds for each signal, and a way to deliver one. */
export class FakeSignals {
  constructor() {
    /** @type {Set<{ signal: NodeJS.Signals, listener: Listener }>} */
    this.listeners = new Set();
  }

  /**
   * @param {NodeJS.Signals} signal - A signal name.
   * @param {Listener} listener - What hears it.
   */
  on(signal, listener) {
    this.listeners.add({ listener, signal });
  }

  /**
   * @param {NodeJS.Signals} signal - A signal name.
   * @param {Listener} listener - What hears it no longer.
   */
  removeListener(signal, listener) {
    for (const entry of this.listeners) {
      if (entry.signal === signal && entry.listener === listener) {
        this.listeners.delete(entry);
      }
    }
  }

  /**
   * @param {NodeJS.Signals} signal - A signal name.
   * @returns {number} How many listeners it has.
   */
  count(signal) {
    return [...this.listeners].filter((entry) => entry.signal === signal).length;
  }

  /** @param {NodeJS.Signals} signal - The signal to deliver. */
  emit(signal) {
    for (const entry of this.listeners) {
      if (entry.signal === signal) {
        entry.listener(signal);
      }
    }
  }
}
