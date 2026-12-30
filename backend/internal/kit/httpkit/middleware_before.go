package httpkit

import "net/http"

// RequestFunc returns the request to serve in place of r, or an error to
// answer instead. On success, the request it returns is never nil.
type RequestFunc func(r *http.Request) (*http.Request, error)

// Before returns route middleware that runs f before the next handler and
// serves the request f returns. An error from f is returned as is, and the
// next handler doesn't run.
func Before(f RequestFunc) RouteMiddleware {
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			served, err := f(r)
			if err != nil {
				return err
			}
			return next(w, served)
		}
	}
}
