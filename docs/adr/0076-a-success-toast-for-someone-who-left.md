# 0076. A success toast for someone who left

- Status: Accepted
- Date: 2026-12-29
- Tags: front-end, ux, accessibility
- Amends: [0041](0041-feedback-toasts-page-states-and-navigation-progress.md)
  (a success toast also tells someone who left while the action ran that it
  succeeded, even where the result shows)

## Context

[0041](0041-feedback-toasts-page-states-and-navigation-progress.md) has no
success toast while the result is visible. Creating or editing a card opens
its page, and deleting it there opens the list, so the next page is the
confirmation.

Someone who goes to another page while the action runs stays there when it
succeeds, so they never see that next page. The page they chose may show the
result (the list, the deleted card's page) or not (another card, a new form).
Someone who pressed Back before the page they chose opened is still where the
action started, with no word that it succeeded.

## Decision

This record amends one rule of 0041, that there is no success toast while the
result is visible. The rest of 0041 stays in force.

- **Someone who left while an action ran gets a success toast** once it
  succeeds, whatever the page they're on shows. Leaving is what the action's
  page already watches for: choosing another page, even one that hasn't opened
  or that they came back from.
- **A logout or a session's end while the action runs counts as leaving too.**
  The change did succeed, which someone whose session ended needs to know.
  The rule of [0075](0075-one-client-owns-the-tabs-session.md) that an answer
  is worth nothing then is about the cache, and still holds.
- **Someone who hasn't left gets none.** The page that opens is the result.
- **Nothing checks whether the result is visible.** Only each page knows what
  it shows, and even a list that has the card may not have it in view.
- **A success toast goes by itself** after a few seconds: missing it loses
  nothing the user must act on. It pauses while hovered or focused, as 0041
  decides for every toast, and is announced politely, without interrupting.
- **The action's page shows it**, from the handler that decides whether to
  open the next page. A delete in the overview, which opens no page, isn't
  covered: its dialog blocks the page while the delete runs, so only the
  browser's Back or Forward can leave, and a failure still shows its toast.

## Alternatives considered

- **Skipping the toast where the result shows.** No repetition, but every page
  would have to say which results it shows, and a list whether the card is in
  view. A wrong answer leaves the user with no word at all.
- **A success toast for every action.** One rule, but 0041's reason against it
  holds: for someone who stayed, it repeats the page that just opened.
- **A success toast that stays until dismissed.** It can't be missed, but
  leaves something to clear away after an action that went well.

## Consequences

- The toast sometimes repeats what the page shows, such as "Card deleted" over
  the deleted card's page. That is accepted, for a rule with no exceptions.
- The toast can show on the login page, and to the next user of the tab. That
  is accepted: it says nothing of the card or of whose it was.
- A new page gets this without saying what it shows.
- Someone who looks away for those seconds can miss the toast. The overview
  still shows that the card is new, changed or gone.
- Browser tests check each action both ways: with the toast after leaving, and
  without it after staying.
