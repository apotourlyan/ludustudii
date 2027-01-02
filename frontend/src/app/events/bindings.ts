import type { StreamBinding } from "@/api/events";
import { lcardsStream } from "@/api/lcards";

// The services whose events the stream carries, each by the binding its client
// declares (ADR 0065): the stream listens to their names, the relay carries
// their events, and every tab applies each to its cache, in the order of their
// numbers, through its binding (follow.ts). A service whose events the stream
// carries adds its binding here, and nothing else in the process changes.
//
// Each binding takes its own service's events, a type the list can't
// name: it holds them as bindings of never, which follow.ts casts to.
export const streamBindings: readonly StreamBinding<never>[] = [lcardsStream];

// Each binding, by the names of its events.
const bindingsByName = new Map(
  streamBindings.flatMap((binding) => binding.names.map((name) => [name, binding] as const)),
);

// The binding of this service, if it has one.
export function findServiceBinding(service: string): StreamBinding<never> | undefined {
  return streamBindings.find((binding) => binding.service === service);
}

// The binding whose service the event of this name is, if any's.
export function findEventBinding(name: string): StreamBinding<never> | undefined {
  return bindingsByName.get(name);
}

// The names of every binding's events.
export const streamEventNames: readonly string[] = streamBindings.flatMap(
  (binding) => binding.names,
);
