// Package domain holds the rules and constants shared by the learning card
// endpoints.
package domain

import "time"

// CardsPath is the base URL path of the learning cards resource.
const CardsPath = "/api/library/cards"

// LatestChangeHeader is the response header with the number of the owner's
// latest change, on every answer that reads cards. It's read with them, so the
// answer has every change up to it (ADR 0080).
const LatestChangeHeader = "X-Latest-Change"

// Page size limits for listing learning cards. ListDefaultLimit applies when
// the request gives no limit.
const (
	ListDefaultLimit = 20
	ListMinLimit     = 1
	ListMaxLimit     = 100
)

// ChangesLimit is how many cards, created, updated or deleted, an answer about
// changes holds at most. When there are more, a client reloads its cards
// instead (ADR 0080).
const ChangesLimit = 100

// How deleted cards are removed for good (ADR 0080): a card once it was
// deleted longer ago than DeletedCardRetention, by a job that runs every
// DeletedCardCleanupInterval and removes at most DeletedCardCleanupBatch
// cards a run, which leaves the rest to the next one.
const (
	DeletedCardRetention       = 30 * 24 * time.Hour
	DeletedCardCleanupInterval = time.Hour
	DeletedCardCleanupBatch    = 1000
)
