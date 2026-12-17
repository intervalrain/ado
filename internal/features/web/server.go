package web

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed index.html
var indexHTML string

var (
	errNothing  = errors.New("nothing to change")
	errReadBack = errors.New("saved, but the item could not be read back; reload the page")
)

// Server is the dashboard's HTTP handler. It holds the PAT-bearing client, so
// every API call must carry the page's token and arrive on a loopback Host.
type Server struct {
	src        Source
	webBase    string
	closedDays int
	token      string
	now        func() time.Time
	deps       *depReader
}

// NewServer builds the handler. webBase + <id> is an item's ADO web URL.
func NewServer(src Source, webBase string, closedDays int) (*Server, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	return &Server{src: src, webBase: webBase, closedDays: closedDays, token: hex.EncodeToString(buf), now: time.Now,
		deps: newDepReader(src, webBase)}, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !loopbackHost(r.Host) { // blocks DNS rebinding
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	if r.URL.Path == "/" && r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(strings.Replace(indexHTML, "__ADO_TOKEN__", s.token, 1)))
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Ado-Token")), []byte(s.token)) != 1 {
		writeErr(w, http.StatusForbidden, "missing or wrong token; reload the page")
		return
	}

	switch {
	case r.URL.Path == "/api/board" && r.Method == http.MethodGet:
		b, err := BuildBoard(s.src, s.webBase, s.closedDays, s.now())
		if err != nil {
			writeErr(w, http.StatusBadGateway, adoMessage(err))
			return
		}
		writeJSON(w, http.StatusOK, b)

	case r.URL.Path == "/api/burndown" && r.Method == http.MethodGet:
		it := r.URL.Query().Get("iteration")
		if it == "" {
			writeErr(w, http.StatusBadRequest, "iteration is required")
			return
		}
		bd, err := BuildBurndown(s.src, it, s.now())
		switch {
		case errors.Is(err, errNoSprint), errors.Is(err, errNoSprintDates):
			writeErr(w, http.StatusBadRequest, err.Error())
		case err != nil:
			writeErr(w, http.StatusBadGateway, adoMessage(err))
		default:
			writeJSON(w, http.StatusOK, bd)
		}

	case r.URL.Path == "/api/pulls" && r.Method == http.MethodGet:
		prs, err := BuildPulls(s.src)
		if err != nil {
			writeErr(w, http.StatusBadGateway, adoMessage(err))
			return
		}
		writeJSON(w, http.StatusOK, prs)

	case r.URL.Path == "/api/deps" && r.Method == http.MethodGet:
		g, err := s.deps.Build(r.URL.Query().Get("root"))
		switch {
		case errors.Is(err, errBadRoot):
			writeErr(w, http.StatusBadRequest, err.Error())
		case err != nil:
			writeErr(w, http.StatusBadGateway, adoMessage(err))
		default:
			writeJSON(w, http.StatusOK, g)
		}

	case strings.HasPrefix(r.URL.Path, "/api/items/") && r.Method == http.MethodPost:
		id, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/api/items/"))
		if err != nil || id <= 0 {
			writeErr(w, http.StatusBadRequest, "bad work item id")
			return
		}
		var body Change
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "bad request body")
			return
		}
		it, err := Apply(s.src, id, body, s.now())
		switch {
		case errors.Is(err, errNothing):
			writeErr(w, http.StatusBadRequest, err.Error())
		case err != nil:
			writeErr(w, http.StatusBadGateway, adoMessage(err))
		default:
			writeJSON(w, http.StatusOK, it)
		}

	default:
		writeErr(w, http.StatusNotFound, "no such endpoint")
	}
}

func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

var adoMsgRE = regexp.MustCompile(`"message"\s*:\s*"((?:[^"\\]|\\.)*)"`)

// adoMessage pulls ADO's human message out of an "API 400: {json}" error.
func adoMessage(err error) string {
	s := err.Error()
	if m := adoMsgRE.FindStringSubmatch(s); m != nil {
		var msg string
		if json.Unmarshal([]byte(`"`+m[1]+`"`), &msg) == nil {
			return msg
		}
	}
	if len(s) > 400 {
		s = s[:400]
	}
	return s
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
