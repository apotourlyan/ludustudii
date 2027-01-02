// The render helpers and the fake backend that the browser tests share:
// queries reach the fake, links work in the router, a hook can navigate
// in one, whose check runs on every load, and nothing carries over from
// one test to the next. The tests
// run in this order.

import { useSuspenseInfiniteQuery, type QueryClient } from "@tanstack/react-query";
import { Link, redirect, useLocation, useNavigate } from "@tanstack/react-router";
import { http, HttpResponse } from "msw";
import { beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";

import { logInSampleUser } from "@/api/identity/fake/factories";
import { lcardQueries } from "@/api/lcards";
import { makeCards } from "@/api/lcards/fake/factories";
import { cardStore } from "@/api/lcards/fake/store";

import { fakeBackend } from "./fake-backend";
import { renderHookWithProviders, renderWithProviders } from "./render";

// The cards of every page of the list the cache holds, as a page reads them.
function cachedCards(queryClient: QueryClient) {
  return queryClient
    .getQueryData(lcardQueries.list().queryKey)
    ?.pages.flatMap((listPage) => listPage.items);
}

// A component that reads the cards query and links to each card.
function CardLinks() {
  const { data: cards } = useSuspenseInfiniteQuery(lcardQueries.list());
  if (cards.length === 0) {
    return <p>No cards</p>;
  }
  return (
    <ul>
      {cards.map((card) => (
        <li key={card.id}>
          <Link to="/library/cards/$cardId" params={{ cardId: card.id }}>
            {card.title}
          </Link>
        </li>
      ))}
    </ul>
  );
}

// The card routes need a logged-in user (ADR 0055): every test logs in the
// sample user, who owns the cards it seeds. setup.browser.ts logs out
// after each test.
let owner: string;

beforeEach(() => {
  owner = logInSampleUser();
});

test("a component reads the fake's cards and links to them in the router", async () => {
  const [first, second] = makeCards(2, (index) => ({ title: `Seeded ${index + 1}` }));
  cardStore.seed(owner, [first!, second!]);

  const { queryClient } = await renderWithProviders(<CardLinks />, { url: "/library/cards" });

  // The list is newest first.
  await expect.element(page.getByRole("listitem").first()).toHaveTextContent("Seeded 2");
  await expect
    .element(page.getByRole("link", { name: "Seeded 1" }))
    .toHaveAttribute("href", `/library/cards/${first!.id}`);
  expect(cachedCards(queryClient)).toHaveLength(2);
});

test("the next test starts with an empty fake and an empty cache", async () => {
  const { queryClient } = await renderWithProviders(<CardLinks />, { url: "/library/cards" });

  await expect.element(page.getByText("No cards")).toBeVisible();
  expect(cachedCards(queryClient)).toEqual([]);
});

test("a hook reads the fake's cards", async () => {
  cardStore.seed(owner, makeCards(3));

  const { result } = await renderHookWithProviders(() =>
    useSuspenseInfiniteQuery(lcardQueries.list()),
  );

  await expect.poll(() => result.current?.data).toHaveLength(3);
});

test("a hook in a router reads the router and navigates in it", async () => {
  const { act, result, router } = await renderHookWithProviders(
    () => {
      const navigate = useNavigate();
      const { pathname } = useLocation();
      return { navigate, pathname };
    },
    { url: "/library/cards?view=grid" },
  );
  expect(result.current.pathname).toBe("/library/cards");

  await act(() => result.current.navigate({ to: "/library/cards/new" }));

  await expect.poll(() => result.current.pathname).toBe("/library/cards/new");
  expect(router.state.location.pathname).toBe("/library/cards/new");
});

test("a hook's router runs its check, with the query client, on every load", async () => {
  const seen: { pathname: string; queryClient: QueryClient }[] = [];
  const { act, queryClient, result, router } = await renderHookWithProviders(() => useNavigate(), {
    url: "/library/cards/new",
    beforeLoad: ({ context, location }) => {
      seen.push({ pathname: location.pathname, queryClient: context.queryClient });
      if (location.pathname === "/library") {
        throw redirect({ to: "/library/cards" });
      }
    },
  });

  await act(() => result.current({ to: "/library" }));
  await act(() => router.invalidate());

  expect(router.state.location.pathname).toBe("/library/cards");
  expect(seen.map(({ pathname }) => pathname)).toEqual([
    "/library/cards/new",
    "/library",
    "/library/cards",
    "/library/cards",
  ]);
  expect(seen.every((load) => load.queryClient === queryClient)).toBe(true);
});

test("a test changes what the fake answers", async () => {
  fakeBackend.use(
    http.get("/api/library/cards", () =>
      HttpResponse.json(
        { items: [], next_cursor: null },
        { status: 200, headers: { "X-Latest-Change": "0" } },
      ),
    ),
  );
  cardStore.seed(owner, makeCards(1));

  await renderWithProviders(<CardLinks />, { url: "/library/cards" });

  await expect.element(page.getByText("No cards")).toBeVisible();
});

test("the next test gets the fake's own answers again", async () => {
  cardStore.seed(
    owner,
    makeCards(1, () => ({ title: "Back to the fake" })),
  );

  await renderWithProviders(<CardLinks />, { url: "/library/cards" });

  await expect.element(page.getByText("Back to the fake")).toBeVisible();
});
