package lcards

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/changes"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/create"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/get"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/list"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/remove"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/update"
)

// RegisterRoutes registers the learning card endpoints on router, under
// domain.CardsPath:
//
//	GET    /api/library/cards          list cards, newest first (list)
//	POST   /api/library/cards          create a card (create)
//	GET    /api/library/cards/changes  list the changes since a change (changes)
//	GET    /api/library/cards/{id}     get a card (get)
//	PUT    /api/library/cards/{id}     replace a card's title and description
//	                                   (update)
//	DELETE /api/library/cards/{id}     delete a card (remove)
//
// GET also serves HEAD. The API answers other methods on these paths with 405
// and an Allow header, and deeper paths with 404. Every route requires a
// session, and a card belongs to the user who created it (ADR 0055). The client
// app asks for the changes on its own, so that's a background route, which
// doesn't extend the session (ADR 0079). Each card's creation, update and
// deletion is published as an event (publishes.go), which the event stream
// carries to the card's owner (ADR 0065).
func (s *Service) RegisterRoutes(router *httpkit.Router) {
	l := list.NewHandler(list.NewStore(s.db))
	g := get.NewHandler(get.NewStore(s.db))
	ch := changes.NewHandler(changes.NewStore(s.db))
	c := create.NewHandler(create.NewStore(s.db), s.events)
	u := update.NewHandler(update.NewStore(s.db), s.events)
	d := remove.NewHandler(remove.NewStore(s.db), s.events)

	router.HandleFunc("GET "+domain.CardsPath, l.Handle)
	router.HandleFunc("POST "+domain.CardsPath, c.Handle)
	router.HandleBackgroundFunc("GET "+domain.CardsPath+"/changes", ch.Handle)
	router.HandleFunc("GET "+domain.CardsPath+"/{id}", g.Handle)
	router.HandleFunc("PUT "+domain.CardsPath+"/{id}", u.Handle)
	router.HandleFunc("DELETE "+domain.CardsPath+"/{id}", d.Handle)
}
