package lcards

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/create"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/get"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/list"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/remove"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/update"
)

// RegisterRoutes registers the learning card endpoints on api, under
// domain.CardsPath:
//
//	GET    /api/library/cards       list cards, newest first (list)
//	POST   /api/library/cards       create a card (create)
//	GET    /api/library/cards/{id}  get a card (get)
//	PUT    /api/library/cards/{id}  replace a card's title and description (update)
//	DELETE /api/library/cards/{id}  delete a card (remove)
//
// GET also serves HEAD. The API answers other methods on these paths with 405
// and an Allow header, and deeper paths with 404. Every route is public for
// now.
func (s *Service) RegisterRoutes(api *httpkit.API) {
	l := list.NewHandler(list.NewStore(s.db))
	g := get.NewHandler(get.NewStore(s.db))
	c := create.NewHandler(create.NewStore(s.db))
	u := update.NewHandler(update.NewStore(s.db))
	d := remove.NewHandler(remove.NewStore(s.db))

	// The cards have no owner yet, so they stay open to anonymous requests
	// until ownership arrives (ADR 0047); then they move to HandleFunc.
	api.HandlePublicFunc("GET "+domain.CardsPath, l.Handle)
	api.HandlePublicFunc("POST "+domain.CardsPath, c.Handle)
	api.HandlePublicFunc("GET "+domain.CardsPath+"/{id}", g.Handle)
	api.HandlePublicFunc("PUT "+domain.CardsPath+"/{id}", u.Handle)
	api.HandlePublicFunc("DELETE "+domain.CardsPath+"/{id}", d.Handle)
}
