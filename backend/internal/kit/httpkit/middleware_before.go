package httpkit

import "net/http"

// RequestFunc returns the request to serve in place of r, or an error to
// answer instead. On success, the request it returns is never nil.
type RequestFunc func(r *http.Request) (*http.Request, error)

// Before returns middleware that runs f before the next handler and serves
// the request f returns. An error from f goes to onError with the original
// request, and the next handler doesn't run.
func Before(f RequestFunc, onError ErrorHandler) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			served, err := f(r)
			if err != nil {
				onError(w, r, err)
				return
			}
			next.ServeHTTP(w, served)
		})
	}
}
