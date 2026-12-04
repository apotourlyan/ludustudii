# 0052. Rate limits key IPv6 clients by their /64 network

- Status: Accepted
- Date: 2026-12-04
- Tags: back-end, security, api
- Amends: [0048](0048-request-limits-for-login-and-registration.md)

## Context

[0048](0048-request-limits-for-login-and-registration.md) limits login and
registration per client IP, and takes the connection's address as the
client. With IPv4, one machine has about one address. With IPv6, a provider
typically assigns a home network or a server a whole /64, which is 2⁶⁴
addresses, and any machine in it can send from any of them. Keyed per
address, every request could get a fresh bucket, and the per-IP limits
would stop nothing.

## Decision

This record amends one rule of 0048, "The client IP is the connection's
address", as follows. The rest of 0048 stays in force.

- **The client is the connection's address, keyed by network.** An IPv4
  address is the key as it is. An IPv6 address is keyed by its /64 network.
  An IPv4-mapped IPv6 address (`::ffff:a.b.c.d`) counts as the IPv4 address
  it maps.
- Headers such as `X-Forwarded-For` are still ignored until a trusted proxy
  list exists, as 0048 says.

## Alternatives considered

- **The full IPv6 address.** It's what 0048 said, but it lets one client
  rotate through its /64 and never reach a limit.
- **A wider prefix (/56 or /48).** Some providers assign one, so it would
  catch more rotation, but it would put unrelated customers of providers
  that assign /64s into one bucket.
- **Limits on several prefix lengths at once.** These are stronger against
  rotation across a /48, but cost more bookkeeping than one instance and
  low-value targets need now.

## Consequences

- Every device behind one /64, typically one home network, shares a bucket.
  This is the IPv6 equivalent of IPv4 behind NAT, which 0048 already
  accepts.
- A client assigned a /56 or a /48 can still spread attempts over several
  /64s. The per-account limit on failed logins still applies to each
  account.
- `httpkit.ClientNetwork` computes the key, and its tests pin the rules
  above.
