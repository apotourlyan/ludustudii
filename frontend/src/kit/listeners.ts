// What code outside an event's owner sees of its listeners: it can listen,
// but not tell (ADR 0061).
export interface Subscribable<E> {
  // Calls the listener with each event told, until the returned function
  // is called.
  on(listener: (event: E) => void): () => void;
}

// A set of listeners to the events of type E that a piece of code tells of,
// such as each API response (ADR 0061). The event's owner keeps the
// Listeners and exports it as a Subscribable, so only the owner can tell.
export interface Listeners<E> extends Subscribable<E> {
  // Calls each listener with the event, in the order they were added. A
  // listener that throws stops neither the others nor the caller: its error
  // goes to reportError, which reports it as the window's uncaught error.
  tell(event: E): void;
}

export function createListeners<E>(): Listeners<E> {
  const listeners = new Set<(event: E) => void>();
  return {
    on(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    tell(event) {
      for (const listener of listeners) {
        try {
          listener(event);
        } catch (error) {
          reportError(error);
        }
      }
    },
  };
}
