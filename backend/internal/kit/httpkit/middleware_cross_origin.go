package httpkit

import (
	"net/http"
)

// CrossOriginProtection rejects unsafe requests (any method but GET, HEAD and
// OPTIONS) that a browser sent from another origin, as judged by
// http.CrossOriginProtection from Sec-Fetch-Site or Origin, reporting
// ErrCrossOriginRequest to onError. Requests without either header, such as
// those of non-browser clients, pass. No origin is trusted.
func CrossOriginProtection(onError ErrorHandler) Middleware {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		onError(w, r, ErrCrossOriginRequest)
	}))
	return protection.Handler
}
