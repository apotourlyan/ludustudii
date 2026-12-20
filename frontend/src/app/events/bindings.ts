import type { StreamBinding } from "@/api/events";
import { lcardsStream } from "@/api/lcards";

// The services whose events the stream carries, each by the binding its
// client declares (ADR 0065): the stream listens to their names, the relay
// carries their events, every tab writes each into its cache through its
// binding (follow.ts), and each opening of the stream invalidates their
// keys. A service whose events the stream carries adds its binding here,
// and nothing else in the process changes.
//
// Each binding takes its own service's events, a type the list can't
// name: it holds them as bindings of never, which follow.ts casts to.
export const streamBindings: readonly StreamBinding<never>[] = [lcardsStream];

// The names of every binding's events.
export const streamEventNames: readonly string[] = streamBindings.flatMap(
  (binding) => binding.names,
);
