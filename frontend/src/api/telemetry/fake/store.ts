// The fake telemetry service's state, without HTTP (ADR 0032): the error
// reports it received, in the order they arrived, which tests read. The
// backend logs them and keeps nothing; the fake keeps them in memory, which
// a reload empties.

import type { components } from "../../schema.gen";

export type ClientErrorReport = components["schemas"]["ClientErrorReport"];

export class ClientErrorStore {
  #reports: ClientErrorReport[] = [];

  receive(reports: readonly ClientErrorReport[]): void {
    this.#reports.push(...reports);
  }

  // Every report received, oldest first.
  reports(): readonly ClientErrorReport[] {
    return [...this.#reports];
  }

  reset(): void {
    this.#reports = [];
  }
}

export const clientErrorStore = new ClientErrorStore();
