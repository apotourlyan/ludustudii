# 0066. Modules talk through contracts and a dispatcher

- Status: Accepted, Amended by
  [0077](0077-one-time-limit-for-work-that-uses-the-database.md) (an
  answerer's context is the asker's with a limit)
- Date: 2026-12-17
- Tags: back-end, architecture
- Amends: [0001](0001-single-binary-services-as-packages.md) (services
  interact only through contracts and the dispatcher, where 0001 also
  allowed a narrow interface wired in `internal/app`)

## Context

Services are packages of one binary that will be extracted, each with its
own database, and they don't import each other
([0001](0001-single-binary-services-as-packages.md)). Until now each
interaction between them was wired by hand in `internal/app`: identity told
the events service about deleted sessions through an interface identity
declared and took in `New`, and lcards encoded its events in the event
stream's wire format and published them to the events service's broker.

Each new interaction added another interface and another rule about the
order services are built in. Nothing showed in one place what a service
offers the others or takes from them, and one service could end up holding
a reference to another that holds one back.

Interactions come in two kinds. An event says something happened, such as a
session being deleted: its publisher doesn't care who reacts, or whether
anyone does. A question needs an answer, such as whether a session is still
active: exactly one service can give it, and the asker can't go on without
it.

## Decision

### Contracts

- **Each service publishes a contract package,**
  `internal/services/<svc>/contract`: the events it publishes, and the
  questions it answers with their answers. They're plain types, named for
  the event in the past tense (`SessionDeleted`) or the question
  (`IsSessionActive`, answered by `IsSessionActiveAnswer`), importing
  nothing from any service.
- **Each event and question names itself** with a `DispatchKey` method,
  returning `"<service>.<name>"` in snake case (`identity.session_deleted`),
  which the dispatcher keys it by. A key is unique across services and
  never changes once published: after the split it becomes the event's
  topic or the question's method.
- **A service imports another service only through its contract**, and a
  contract imports no service; a check in `make check` enforces both.

### The dispatcher

- **`kit/dispatch` carries every interaction between services.** A service
  holds no reference to another.
- **Events:** `Publish(ctx, event)` delivers the event to every subscriber of
  its key, none included, in the publisher's goroutine, in the order they
  were registered. A publisher publishes after its change is committed. A
  subscriber's error or panic is logged and stops nothing else; the
  publisher can't be failed by a subscriber.
- **Questions:** an asker's generic method `Ask[Q, A](ctx, q)` returns the
  answer of the one answerer of `Q`, or its error, which the asker handles.
  A service binds each question it asks once, as a method value
  (`asker.Ask[Q, A]`), and its slices hold only that function. A panicking
  answerer is logged and its panic returned as an error.
- **A subscriber gets the publisher's context without its cancellation:**
  the event's change is already committed, so its subscribers finish even
  when the client has left.
- **An answerer gets the asker's context as it is:** the asker waits for
  the answer, so once the asker is gone, the work behind the answer stops
  too.
- **A service takes the role it sends with:** `dispatch.Publisher` to
  publish, `*dispatch.Asker` to ask, never the dispatcher itself, which only
  `internal/app` holds. A service that only receives takes neither.

### Declaring the graph

- **Each service declares its roles**, in a file per role it has:
  `publishes.go` (`Publishes`), `subscribes.go` (`Subscribes`),
  `answers.go` (`Answers`) and `asks.go` (`Asks`).
- **Each key has one owner:** each event has one publisher and each
  question one answerer, the service whose contract defines it.
  Registering a key a second time fails the check, whoever registers it.
- **`internal/app` registers them, then checks the graph** before serving:
  every key is owned once, and every subscription and every question asked
  has an owner, of its own type. A failed check stops the start.
  Publishing or asking anything no service declared panics, as does doing
  either before the check, so no interaction escapes it, in tests
  included. The check logs the graph, each event and question with whose
  it is and who takes it.

### Later

- **Delivery stays synchronous, and nothing is stored, until an event
  must not be lost**, such as an account's deletion reaching library. That
  event brings an outbox: the publisher writes it in its change's
  transaction, `Publish` takes that transaction, and delivery becomes
  asynchronous and retried.
- **After the split**, a question becomes a call to the answering service
  and an event a message on a bus. The contracts become their schemas, and the
  dispatcher is where the remote transport plugs in; the services don't
  change.

## Alternatives considered

- **An interface per interaction, wired in `internal/app`.** What services
  did until now: the compiler checks each one, but every new interaction
  adds plumbing and build-order rules, and the graph is spread across
  `New` signatures.
- **Contracts as constructor parameters for questions, the dispatcher for
  events only.** More idiomatic Go, and the compiler sees each dependency,
  but it keeps one service holding another, and two mechanisms to learn.
- **A dispatcher keyed by name, with untyped payloads.** One mechanism, but
  the compiler checks nothing; typed events and questions keep it checked.
- **Building the remote transports now** (RPC stubs and a message bus run
  in-process). Infrastructure nobody uses as intended until there's a
  second process.

## Consequences

- Services know each other only through contract types and two roles, and
  the whole graph is declared, checked at every start and logged.
- A dependency between services no longer shows in `New`'s signature; the
  declarations, the check and the logged graph show it instead, and a
  missing answerer fails the start rather than the compile.
- An event or question costs a type, a declaration on each side, and a
  handler; adding one never changes another service's code.
- Enforced by the dispatcher's check, the boundary check in `make check`
  and this record.
