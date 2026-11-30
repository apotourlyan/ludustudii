package httpkit

import (
	"fmt"
	"net/http"
)

// Recover converts panics to central errors, while allowing ErrAbortHandler
// to terminate a connection as required by net/http.
func Recover(onError ErrorHandler) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if p := recover(); p != nil {
					if p == http.ErrAbortHandler { //nolint:errorlint // net/http rethrows only the exact abort sentinel.
						panic(p)
					}
					err, ok := p.(error)
					if !ok {
						err = fmt.Errorf("%v", p)
					}
					onError(w, r, err)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
