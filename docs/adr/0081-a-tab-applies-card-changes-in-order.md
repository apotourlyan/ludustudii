# 0081. A tab applies card changes in order

- Status: Accepted
- Date: 2026-12-30
- Tags: front-end, architecture
- Amends: [0065](0065-card-changes-pushed-over-server-sent-events.md) (a tab
  applies events in the order of their numbers, and asks for what it missed
  instead of invalidating at every opening; a card goes where its ID puts it in
  a list; the names of the relay's channel and the stream's lock carry the
  user's ID) and
  [0072](0072-changes-are-written-into-the-cache-and-a-fetch-under-way-finishes.md)
  (numbers order changes, not `updated_at`; the answer to a save or a delete is
  written in its turn, a save's makes the card's detail only when nothing newer
  is known, and either can wait for changes the tab missed)

## Context

The server numbers an owner's changes without gaps, and answers what changed
since a number ([0080](0080-card-changes-are-numbered-per-owner.md)).

A tab hears of changes from events, from the answers to its own saves and
deletes, and from fetches, in any order, and misses some: while the stream is
down, or between a new tab's first fetch and its first event. Applied as they
come, an old change can undo a newer one, such as a save answered after its
card's deletion.

## Decision

### The rule

A tab has one number, N: it has every change up to N. When it hears of a
change, from an event or the answer to its own save or delete, the change's
number is:

- **N or lower: it ignores it.** One exception: a save's answer numbered
  exactly N may still make the card's detail, as nothing newer is known.
- **N+1: it applies it**, and is at N+1.
- **Higher: something is missing**, so it asks for the changes since N.

What goes with it:

- **A higher number from a stream that opened, or from the tab that holds the
  stream, means the same.** It may come before or after any change, since it
  only says whether the tab is behind. The tab that holds the stream passes it
  on, and tells a tab that starts the highest number it has seen.
- **After an answer, the tab is at the answer's latest change**, and asks again
  if it has heard of a higher number meanwhile.
- **A save or a delete whose answer leaves a gap finishes once the tab has
  caught up**, or failed to. It never fails because of it.
- **The first number is the lowest of the tab's first answers**, those to its
  own saves and deletes included: a fetch already under way when the tab got
  its number can lower it. Until it has one, a tab only remembers the highest
  number it hears of. The number is dropped with the cache.
- **A 404 `not_found` to a save or a delete has no number.** It's applied as the
  card's deletion at once (0072), and leaves N as it is.

### Asking

- **Tabs take turns, with a Web Lock.** A tab that has it asks only if it's
  still behind, and sends the answer to every tab, with the number it asked
  from. A tab applies it if its own number is at or above that one and below
  the answer's latest change. One further behind asks on its own turn.
- **Told to reload, or when asking fails, a tab invalidates its cards.** It
  tells no other tab. After a reload it's at the answer's latest change. After a
  failure its number stays, and the next change or opening makes it ask again.
- **A tab gives up after 15 seconds**, which is a failure to ask. Otherwise a
  request that's never answered would block every other tab.
- **An answer that falls short is a failure to ask too**: one that doesn't reach
  the number the tab had heard of when it sent the request. Otherwise the tab
  would still be behind, and could ask forever.
- **The names of the relay's channel and of both locks carry the user's ID**,
  so tabs of different users never hear each other or wait for each other. An
  answer that comes after the user changed is dropped.
- **The stream process still knows no service.** It carries the numbers, and
  the service's binding asks and writes.

### Writing a card

- **A list that has the card replaces it. One that doesn't puts a created card,
  or one from an answer to asking, where its ID goes**, or leaves it out when
  that's past the end of its last page and more pages exist: its own page brings
  it. A page ends with the last card it was fetched with, even once that card is
  deleted, since the next page starts after it.
- **An update alone adds no card**, from an event or the answer to a save.
  Changes are applied in order, so a list that lacks the card is right: the card
  is past the last loaded one, or a 404 or a page fetched after its deletion
  said that it's gone.
- **A list ignores a change numbered at or below the number it was fetched at**,
  since it already includes it. Each page keeps its answer's latest change in
  the cache, and the lowest one counts for the list. Otherwise an old change, a
  late save's answer or one written again after a slow fetch, could put a
  deleted card back.
- **A card is never replaced by one with a lower number**, since a fetch can be
  ahead of the tab.
- **A list whose loaded cards are all deleted, while more pages exist, is
  invalidated.** It would show that there are no cards.
- **A stale list that loads its next page is refetched after it.** Loading a
  page marks the whole list fresh, though the others are as old as before.
- **0072's rule for a fetch under way stays**: what's written during a fetch is
  written again onto its result.

## Alternatives considered

- **Applying changes in any order.** The tab would have to remember every
  deleted card, and need rules for when an old answer may still be written.
- **Each tab asking for itself.** Nothing to share or lock, but every open tab
  would ask for the same changes at every reconnection.
- **Finishing a save before the gap is closed.** The page it opens could show
  the card without the change.

## Consequences

- When a stream reconnects, tabs that missed nothing send no request.
  Otherwise one request usually serves the whole browser.
- Changes that arrive out of order cost a request, though nothing was lost.
- When the server doesn't answer, each tab can wait 15 seconds for every tab
  before it, and so can a save or a delete that left a gap.
- While asking fails, a tab applies no events beyond the gap, and shows what it
  fetches.
- An answer to asking that the server read just before a card's deletion can
  show that card again, until the deletion arrives. It happens when the tab
  removed the card after a 404, or fetched the card's page after the deletion.
  We accept it: it corrects itself, and a number per page could make a list
  ignore a change it needs.
- A random test covers the orders: many runs of saves, deletes, late and lost
  events, reloads and fetches, slow ones of a single card included, from a fixed
  seed, end with what the server has, and a list fetched after a card's deletion
  never shows that card again.
- Tests of their own cover a save answered after its card's deletion and a
  refetch, a change written again after a reload, a list whose pages were
  fetched at different numbers, old text shown for a while, a save and a delete
  that wait, a request that's never answered, an answer that falls short, an
  update of a card that's gone, tabs taking turns, and tabs of different users.
