# 0049. Email addresses checked against RFC 5322 syntax

- Status: Accepted
- Date: 2026-12-01
- Tags: back-end, api

## Context

[0046](0046-accounts-and-passwords.md) made the email check deliberately
loose (one `@` with text on both sides) because hand-written email checks,
usually regular expressions, reject real addresses, and only a verification
email proves an address. That loose check also accepts addresses with
spaces, empty dot-separated parts or a display name, which are typos rather
than addresses.

## Decision

- An email is checked against the address syntax of RFC 5322 with the
  standard library's `net/mail.ParseAddress`, and the parsed address must
  equal the input: a display name, angle brackets, a comment or quotes
  that the parser drops make it invalid.
- The check is syntax only. It doesn't check that the domain is a valid
  host name or that it receives mail; only verification proves an address
  ([0046](0046-accounts-and-passwords.md)).
- The check is a shared validator, `validator.Email`.

This amends 0046's "one `@` with text on both sides".

## Alternatives considered

- **The loose check.** Rejects only the obviously broken, but lets typos
  such as a space or a doubled dot through.
- **A regular expression.** Ours to maintain, and the usual source of
  real addresses being rejected.
- **Checking the domain too** (host name rules, a DNS lookup). Rejects
  more typos, but a lookup makes registration depend on the network, and
  verification answers the question properly later.

## Consequences

- Addresses with a quoted local part (`"john doe"@example.com`) are
  rejected; real ones are rare.
- Domains that can't receive mail (`user@example_com`, `user@[192.0.2.1]`)
  pass until verification exists.
