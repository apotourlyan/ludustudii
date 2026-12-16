package httpkit

import (
	"fmt"
	"net/http"
	"time"
)

// StreamWriter writes a response that stays open past the server's write
// timeout, such as an event stream. Each Write gets a deadline of its own
// and is flushed, so it's meant for one Write per message, as kit/sse
// writes them.
type StreamWriter struct {
	w       http.ResponseWriter
	rc      *http.ResponseController
	timeout time.Duration
}

// NewStreamWriter returns a StreamWriter on w whose writes may each take
// timeout. It clears the server's write deadline, which counts from the
// start of the request and would end the stream, and returns the error
// when it can't.
func NewStreamWriter(w http.ResponseWriter, timeout time.Duration) (*StreamWriter, error) {
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		return nil, fmt.Errorf("clear write deadline: %w", err)
	}
	return &StreamWriter{w: w, rc: rc, timeout: timeout}, nil
}

// Write sets the write deadline to the timeout from now, writes p and
// flushes it.
func (s *StreamWriter) Write(p []byte) (int, error) {
	if err := s.rc.SetWriteDeadline(time.Now().Add(s.timeout)); err != nil {
		return 0, fmt.Errorf("set write deadline: %w", err)
	}
	n, err := s.w.Write(p)
	if err != nil {
		return n, err
	}
	if err := s.rc.Flush(); err != nil {
		return n, fmt.Errorf("flush: %w", err)
	}
	return n, nil
}
