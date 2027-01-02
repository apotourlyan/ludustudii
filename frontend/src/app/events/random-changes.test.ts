// The browser's tabs against a server whose cards change, in random orders
// (ADR 0081): creates, updates and deletes by each tab and by another client,
// events that come late, out of order or never, slow and failing requests, of
// the list and of single cards, tabs that open and close, a stream that drops
// and moves to another tab, and changes the server no longer knows. However it
// goes, every tab ends with what the server has, a list never shows a card
// whose deletion it was fetched after, and no card goes back to an older text.
//
// What's real is how a tab keeps its cache: the card queries, their mutations
// and their binding, and the stream's process. The network, the stream's
// connection and the browser's locks are mocks, in memory, so the same seed
// always gives the same run. A failure names its run's seed: run that one alone
// to look into it.

import {
  InfiniteQueryObserver,
  notifyManager,
  QueryClientProvider,
  QueryObserver,
  type InfiniteData,
  type QueryClient,
} from "@tanstack/react-query";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { afterAll, beforeAll, beforeEach, expect, test, vi } from "vitest";

import { getProgress } from "@/api/events";
import { ApiError } from "@/api/http";
import {
  DELETED_CARD,
  lcardKeys,
  lcardQueries,
  lcardsStream,
  useCreateLearningCard,
  useDeleteLearningCard,
  useUpdateLearningCard,
  type LearningCard,
} from "@/api/lcards";
import { makeCards } from "@/api/lcards/fake/factories";
import { CardStore } from "@/api/lcards/fake/store";
import { createListeners } from "@/kit/listeners";
import { sessionClient } from "@/session";

import { createQueryClient } from "../query-client";
import { startCatchUps } from "./catch-up";
import type { ConnectionHandlers } from "./connection";
import { followEventStream } from "./follow";
import { leadEventStream } from "./lead";
import type { EventRelay, EventRelayMessage } from "./relay";

const RUNS = 300;
const STEPS = 90;
const SEED = 174;

const USER = "019a0000-0000-7000-8000-0000000000a1";
const FIRST_CARDS = 5;
const PAGE_SIZE = 3;
const MAX_TABS = 3;
// The kinds of changes, updates twice as often.
const CHANGES = ["create", "update", "update", "remove"] as const;
const CONTENT = { title: "Title", description: "Description." };

// The run under way, which the mocks below reach.
let world: World;

vi.mock("@/api/lcards/requests", () => ({
  getLearningCards: (cursor: string | null, signal: AbortSignal) =>
    world.server.send(() => world.server.readPage(cursor), signal),
  getLearningCard: (id: string, signal: AbortSignal) =>
    world.server.send(() => world.server.readCard(id), signal),
  getLearningCardChanges: (since: number, signal: AbortSignal) =>
    world.server.send(() => world.server.readChanges(since), signal),
  createLearningCard: () => world.server.send(() => world.server.create()),
  updateLearningCard: ({ id }: { id: string }) => world.server.send(() => world.server.update(id)),
  deleteLearningCard: ({ id }: { id: string }) => world.server.send(() => world.server.remove(id)),
}));

vi.mock("./connection", () => ({
  connect: (handlers: ConnectionHandlers) => world.server.connect(handlers),
}));

vi.mock("@/kit/leadership", () => ({
  lead: (_name: string, task: () => () => void) => world.locks.lead(task),
}));

vi.mock("@/kit/turns", () => ({
  takeTurn: <T>(_name: string, signal: AbortSignal, task: () => Promise<T>) =>
    world.locks.takeTurn(signal, task),
}));

// A number from 0 to below 1, from a seed (mulberry32).
function createRandom(seed: number): () => number {
  let state = seed;
  return () => {
    state = (state + 0x6d2b79f5) | 0;
    let mixed = Math.imul(state ^ (state >>> 15), 1 | state);
    mixed = (mixed + Math.imul(mixed ^ (mixed >>> 7), 61 | mixed)) ^ mixed;
    return ((mixed ^ (mixed >>> 14)) >>> 0) / 4_294_967_296;
  };
}

// The browser's locks: one tab leads, and one asks at a time, first come, first
// served.
class Locks {
  readonly #leaders: { start: () => void }[] = [];
  #lastTurn: Promise<void> = Promise.resolve();

  lead(task: () => () => void): () => void {
    let stop: (() => void) | undefined;
    const leader = {
      start: () => {
        stop = task();
      },
    };
    this.#leaders.push(leader);
    if (this.#leaders[0] === leader) {
      leader.start();
    }
    return () => {
      const wasLeading = this.#leaders[0] === leader;
      stop?.();
      this.#leaders.splice(this.#leaders.indexOf(leader), 1);
      if (wasLeading) {
        this.#leaders[0]?.start();
      }
    };
  }

  async takeTurn<T>(signal: AbortSignal, task: () => Promise<T>): Promise<T | undefined> {
    const previous = this.#lastTurn;
    const { promise: ended, resolve: end } = Promise.withResolvers<void>();
    this.#lastTurn = ended;
    await Promise.race([
      previous,
      new Promise<void>((resolve) => signal.addEventListener("abort", () => resolve())),
    ]);
    if (signal.aborted) {
      void previous.then(end);
      return undefined;
    }
    try {
      return await task();
    } finally {
      end();
    }
  }
}

// A request on its way: the server reads or writes at one moment, and the
// answer arrives at a later one.
interface PendingRequest {
  // Undefined until the server has dealt with the request.
  answer: (() => void) | undefined;
  process: () => void;
  fail: () => void;
}

// The server: the cards, the requests it got, the events it has yet to publish,
// and its one stream.
class Server {
  readonly store = new CardStore();
  readonly requests = new Set<PendingRequest>();
  readonly unpublished: EventRelayEvent[] = [];
  // The number of each deletion, by the card's ID.
  readonly deletions = new Map<string, number>();
  // The cursor of each page handed out, and the ID of the page's last card.
  readonly lastCards = new Map<string, string>();
  #stream: { handlers: ConnectionHandlers; open: boolean } | undefined;
  #updates = 0;

  constructor() {
    this.store.seed(USER, makeCards(FIRST_CARDS));
  }

  send<T>(run: () => T, signal?: AbortSignal): Promise<T> {
    return new Promise((resolve, reject) => {
      const end = (finish: () => void) => () => {
        this.requests.delete(request);
        finish();
      };
      const request: PendingRequest = {
        answer: undefined,
        process: () => {
          try {
            const result = run();
            request.answer = end(() => resolve(result));
          } catch (error) {
            request.answer = end(() => reject(error));
          }
        },
        fail: end(() => reject(new ApiError({ kind: "network" }))),
      };
      this.requests.add(request);
      signal?.addEventListener(
        "abort",
        end(() => reject(signal.reason)),
      );
    });
  }

  latestChange(): number {
    return this.store.latestChange(USER);
  }

  cards(): LearningCard[] {
    return this.store.list(USER, { limit: 1000 }).items;
  }

  readPage(cursor: string | null) {
    const page = this.store.list(USER, { limit: PAGE_SIZE, cursor: cursor ?? undefined });
    const last = page.items.at(-1);
    if (page.nextCursor !== null && last !== undefined) {
      this.lastCards.set(page.nextCursor, last.id);
    }
    return {
      items: page.items,
      next_cursor: page.nextCursor,
      latestChange: this.latestChange(),
      lastCardId: last?.id,
    };
  }

  readCard(id: string) {
    const card = this.store.get(USER, id);
    if (card === undefined) {
      throw notFound();
    }
    return { card, latestChange: this.latestChange() };
  }

  readChanges(since: number) {
    return { ...this.store.listChanges(USER, since), latestChange: this.latestChange() };
  }

  create(): LearningCard {
    const card = this.store.create(USER, CONTENT);
    this.unpublished.push({ name: "card.created", data: card });
    return card;
  }

  update(id: string): LearningCard {
    this.#updates += 1;
    const content = { ...CONTENT, title: `Update ${this.#updates}` };
    const result = this.store.replace(USER, id, content);
    if (result.outcome === "not_found") {
      throw notFound();
    }
    this.unpublished.push({ name: "card.updated", data: result.card });
    return result.card;
  }

  remove(id: string) {
    const result = this.store.remove(USER, id);
    if (result.outcome === "not_found") {
      throw notFound();
    }
    const deleted = { id, change_number: result.changeNumber };
    this.deletions.set(id, result.changeNumber);
    this.unpublished.push({ name: "card.deleted", data: deleted });
    return deleted;
  }

  connect(handlers: ConnectionHandlers): () => void {
    const stream = { handlers, open: false };
    this.#stream = stream;
    return () => {
      this.#stream = undefined;
    };
  }

  isStreamOpen(): boolean {
    return this.#stream?.open === true;
  }

  // The stream opens, unless it's open, and tells the latest change.
  openStream(): void {
    if (this.#stream !== undefined && !this.#stream.open) {
      this.#stream.open = true;
      this.#stream.handlers.connected();
      this.#stream.handlers.received({
        name: "card.latest_change",
        data: { change_number: this.latestChange() },
      });
    }
  }

  dropStream(): void {
    if (this.#stream?.open === true) {
      this.#stream.open = false;
      this.#stream.handlers.disconnected();
    }
  }

  // Publishes one of the events, which is lost while the stream is down.
  publish(index: number): void {
    const [event] = this.unpublished.splice(index, 1);
    if (event !== undefined && this.#stream?.open === true) {
      this.#stream.handlers.received(event);
    }
  }
}

type EventRelayEvent = Extract<EventRelayMessage, { kind: "event" }>["event"];

function notFound(): ApiError {
  return new ApiError({
    kind: "http",
    status: 404,
    code: "not_found",
    fieldErrors: [],
    requestId: undefined,
    retryAfterSeconds: undefined,
  });
}

type ListData = InfiniteData<{
  items: LearningCard[];
  next_cursor: string | null;
  latestChange: number;
}>;

// The mutations as a page has them. They need no more of React than one render.
function renderMutations(queryClient: QueryClient) {
  let mutations: Record<"create" | "update" | "remove", (id: string) => Promise<unknown>>;
  function Page() {
    const create = useCreateLearningCard();
    const update = useUpdateLearningCard();
    const remove = useDeleteLearningCard();
    mutations = {
      create: () => create.mutateAsync(CONTENT),
      update: (id) => update.mutateAsync({ id, ...CONTENT }),
      remove: (id) => remove.mutateAsync({ id }),
    };
    return null;
  }
  renderToString(createElement(QueryClientProvider, { client: queryClient }, createElement(Page)));
  return mutations!;
}

// A tab that shows the list, and maybe a card, and follows the stream.
class Tab {
  readonly queryClient = createQueryClient();
  // What the other tabs sent and this one hasn't heard yet, in order.
  readonly inbox: EventRelayMessage[] = [];
  readonly mutations = renderMutations(this.queryClient);
  readonly list = new InfiniteQueryObserver(this.queryClient, {
    ...lcardQueries.list(),
    retryDelay: 0,
  });
  readonly #listeners = createListeners<EventRelayMessage>();
  readonly #close: (() => void)[];
  #leaveCard: () => void = () => undefined;
  // The highest version of each card that each query has shown.
  readonly #shownVersions = new Map<string, number>();

  constructor(send: (from: Tab, message: EventRelayMessage) => void) {
    const relay: EventRelay = {
      on: (listener) => this.#listeners.on(listener),
      send: (message) => {
        this.#listeners.emit(message);
        send(this, message);
      },
      close: () => undefined,
    };
    // As use-event-stream.ts starts and stops them.
    this.#close = [
      startCatchUps(relay, this.queryClient, USER),
      followEventStream(relay, this.queryClient),
    ];
    this.#close.splice(1, 0, leadEventStream(relay, USER));
    this.#close.push(this.list.subscribe(() => undefined));
  }

  close(): void {
    for (const close of this.#close) {
      close();
    }
    this.#leaveCard();
    this.queryClient.clear();
  }

  hearNext(): void {
    const message = this.inbox.shift();
    if (message !== undefined) {
      this.#listeners.emit(message);
    }
  }

  openCard(id: string): void {
    this.#leaveCard();
    const card = new QueryObserver(this.queryClient, { ...lcardQueries.detail(id), retryDelay: 0 });
    this.#leaveCard = card.subscribe(() => undefined);
  }

  listData(): ListData | undefined {
    return this.queryClient.getQueryData<ListData>(lcardKeys.lists());
  }

  listedCards(): LearningCard[] {
    return this.listData()?.pages.flatMap(({ items }) => items) ?? [];
  }

  // What has to hold at every moment.
  check(server: Server, run: string): void {
    const data = this.listData();
    const fetchedAt = Math.min(...(data?.pages.map(({ latestChange }) => latestChange) ?? []));
    for (const { id } of this.listedCards()) {
      const deletion = server.deletions.get(id);
      const isShownAgain = data !== undefined && deletion !== undefined && deletion <= fetchedAt;
      expect(isShownAgain, `${run}: a list fetched after a card's deletion shows it`).toBe(false);
    }
    for (const card of this.listedCards()) {
      this.#checkVersion("list", card, run);
    }
    for (const card of this.#details()) {
      if (card !== undefined && card !== DELETED_CARD) {
        this.#checkVersion("detail", card, run);
      }
    }
  }

  #checkVersion(query: string, { id, change_number: version }: LearningCard, run: string): void {
    const key = `${query} ${id}`;
    const shown = this.#shownVersions.get(key) ?? 0;
    expect(version, `${run}: a card goes back to an older text`).toBeGreaterThanOrEqual(shown);
    this.#shownVersions.set(key, version);
  }

  #details() {
    return this.queryClient
      .getQueriesData<LearningCard | typeof DELETED_CARD>({
        queryKey: [...lcardKeys.all, "detail"],
      })
      .map(([, card]) => card);
  }

  // What has to hold once everything has arrived.
  checkEnd(server: Server, run: string): void {
    expect(getProgress(this.queryClient, lcardsStream).appliedChange, `${run}: the number`).toBe(
      server.latestChange(),
    );
    const cards = server.cards();
    const nextCursor = this.listData()?.pages.at(-1)?.next_cursor ?? null;
    const lastLoaded = nextCursor === null ? "" : server.lastCards.get(nextCursor)!;
    expect(this.listedCards(), `${run}: the list`).toEqual(
      cards.filter(({ id }) => id >= lastLoaded),
    );
    for (const query of this.queryClient
      .getQueryCache()
      .findAll({ queryKey: [...lcardKeys.all, "detail"] })) {
      // One left since it was invalidated is asked for when it's next read.
      if (query.state.data !== undefined && !query.state.isInvalidated) {
        const id = query.queryKey.at(-1);
        expect(query.state.data, `${run}: a card`).toEqual(
          cards.find((card) => card.id === id) ?? DELETED_CARD,
        );
      }
    }
  }
}

// What can happen next, and how often it does against the rest.
type Step = [weight: number, run: () => void];

class World {
  readonly server = new Server();
  readonly locks = new Locks();
  readonly tabs: Tab[] = [];
  readonly #random: () => number;

  constructor(seed: number) {
    this.#random = createRandom(seed);
  }

  #pick<const T extends readonly unknown[]>(items: T): T[number] {
    return items[Math.floor(this.#random() * items.length)];
  }

  openTab(): void {
    const tab = new Tab((from, message) => {
      for (const other of this.tabs) {
        if (other !== from) {
          other.inbox.push(structuredClone(message));
        }
      }
    });
    this.tabs.push(tab);
  }

  #closeTab(tab: Tab): void {
    this.tabs.splice(this.tabs.indexOf(tab), 1);
    tab.close();
  }

  closeTabs(): void {
    for (const tab of this.tabs.toReversed()) {
      this.#closeTab(tab);
    }
  }

  // Another client's change, and a tab's own.
  #changeElsewhere(): void {
    const id = this.#pick(this.server.cards())?.id;
    const kind = this.#pick(CHANGES);
    if (kind === "create" || id === undefined) {
      this.server.create();
    } else {
      this.server[kind](id);
    }
  }

  #changeIn(tab: Tab): void {
    const id = this.#pick(tab.listedCards())?.id;
    const kind = this.#pick(CHANGES);
    if (kind === "create" || id !== undefined) {
      // A failure changes nothing, or the card is gone.
      tab.mutations[kind](id ?? "").catch(() => undefined);
    }
  }

  #load(tab: Tab): void {
    const { hasNextPage, isFetching } = tab.list.getCurrentResult();
    if (isFetching) {
      return;
    }
    if (hasNextPage && this.#random() < 0.5) {
      void tab.list.fetchNextPage();
    } else {
      void tab.list.refetch();
    }
  }

  #arrivals(): Step[] {
    const { server } = this;
    return [
      ...[...server.requests].map(({ answer, process }): Step =>
        answer === undefined ? [3, process] : [2, answer],
      ),
      ...server.unpublished.map((_, index): Step => [1.5, () => server.publish(index)]),
      ...this.tabs
        .filter(({ inbox }) => inbox.length > 0)
        .map((tab): Step => [4, () => tab.hearNext()]),
    ];
  }

  #steps(): Step[] {
    const { server, tabs } = this;
    const steps: Step[] = [
      ...this.#arrivals(),
      ...[...server.requests].map(({ fail }): Step => [0.15, fail]),
      [3, () => this.#changeElsewhere()],
      [0.3, () => server.store.countForgottenChange(USER)],
      // Time passes, enough to give up asking.
      [0.3, () => void vi.advanceTimersByTime(15_000)],
      server.isStreamOpen() ? [0.7, () => server.dropStream()] : [3, () => server.openStream()],
    ];
    if (tabs.length < MAX_TABS) {
      steps.push([0.7, () => this.openTab()]);
    }
    for (const tab of tabs) {
      steps.push([1.5, () => this.#changeIn(tab)], [0.7, () => this.#load(tab)]);
      const card = this.#pick(tab.listedCards());
      if (card !== undefined) {
        steps.push([0.7, () => tab.openCard(card.id)]);
      }
      if (tabs.length > 1) {
        steps.push([0.2, () => this.#closeTab(tab)]);
      }
    }
    return steps;
  }

  #runOne(steps: Step[]): void {
    let left = this.#random() * steps.reduce((sum, [weight]) => sum + weight, 0);
    const step = steps.find(([weight]) => {
      left -= weight;
      return left < 0;
    });
    (step ?? steps.at(-1)!)[1]();
  }

  async step(): Promise<void> {
    this.#runOne(this.#steps());
    await settle();
  }

  // Everything on its way arrives, with no more failures.
  async drain(): Promise<void> {
    for (let arrivals = this.#arrivals(); arrivals.length > 0; arrivals = this.#arrivals()) {
      this.#runOne(arrivals);
      await settle();
    }
  }
}

// Lets what follows a step run: every promise that can settle, and the timers
// that are due, such as a retry's.
const channel = new MessageChannel();

async function settle(): Promise<void> {
  for (let turn = 0; turn < 2; turn += 1) {
    vi.advanceTimersByTime(0);
    await new Promise<void>((resolve) => {
      channel.port1.addEventListener("message", () => resolve(), { once: true });
      channel.port2.postMessage(undefined);
    });
  }
}

beforeAll(() => {
  channel.port1.start();
  // TanStack Query tells its watchers in a timer, by default.
  notifyManager.setScheduler(queueMicrotask);
});

afterAll(() => {
  channel.port1.close();
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  sessionClient.loggedIn(USER);
  return () => {
    vi.useRealTimers();
    sessionClient.reset();
  };
});

test(
  "whatever the order, every tab ends with what the server has",
  { timeout: 60_000 },
  async () => {
    for (let seed = SEED; seed < SEED + RUNS; seed += 1) {
      const run = `run ${seed}`;
      world = new World(seed);
      world.openTab();
      for (let count = 0; count < STEPS; count += 1) {
        await world.step();
        for (const tab of world.tabs) {
          tab.check(world.server, run);
        }
      }

      // The network recovers, and the stream opens once more.
      await world.drain();
      world.server.dropStream();
      world.server.openStream();
      await settle();
      await world.drain();
      for (const tab of world.tabs) {
        if (tab.queryClient.getQueryState(lcardKeys.lists())?.isInvalidated !== false) {
          // A list whose loads all failed is asked for when it's next read.
          void tab.list.refetch();
        }
      }
      await settle();
      await world.drain();

      for (const tab of world.tabs) {
        tab.check(world.server, run);
        tab.checkEnd(world.server, run);
      }
      world.closeTabs();
    }
  },
);
