package viewer

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
)

// shutdownMaxBody bounds the body of POST /api/shutdown, which holds only a pid.
const shutdownMaxBody = 1 << 10

// shutdown stops the server for `hive view stop` and `restart` without a
// signal to a pid that may have been reused. A local process calls it, never
// the browser: the token is required and any Origin is refused, the viewer's
// own included. The body names the pid the caller read from server.json, so a
// server that replaced that one, with the same token after a restart, refuses.
func (s *Server) shutdown(w http.ResponseWriter, r *http.Request) {
	if s.onShutdown == nil {
		httpError(w, http.StatusNotFound, "not found")
		return
	}
	if !allow(w, r, http.MethodPost) {
		return
	}
	if !s.tokenOK(r) || r.Header.Get("Origin") != "" {
		httpError(w, http.StatusForbidden, "forbidden")
		return
	}
	var req struct {
		PID int `json:"pid"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, shutdownMaxBody))
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&req); err == nil && dec.Decode(new(any)) != io.EOF {
			err = io.ErrUnexpectedEOF
		}
	}
	if err != nil || req.PID <= 0 {
		httpError(w, http.StatusBadRequest, "the body must be {\"pid\": <the server's pid>}")
		return
	}
	if req.PID != s.pid {
		httpError(w, http.StatusConflict, "this server has another pid")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(struct {
		PID      int    `json:"pid"`
		StateDir string `json:"state_dir"`
	}{s.pid, filepath.Dir(s.store.Dir())})
	s.shutdownOnce.Do(s.onShutdown)
}
