package updates

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// Server answers the app's update requests from a Store.
type Server struct {
	store Store
	log   *slog.Logger
}

// NewServer returns the service's HTTP handler over store.
func NewServer(store Store, log *slog.Logger) *Server {
	return &Server{store: store, log: log}
}

// Handler routes GET /manifest, GET /assets/<key> and GET /healthz. No answer
// is cached unless its handler says so: a cache that kept an error, such as
// the 404 of an asset published a moment later, would go on serving it.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /manifest", s.manifest)
	mux.HandleFunc("GET /assets/{key}", s.asset)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "ok\n")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

// request is what the app says about itself on a manifest request.
type request struct {
	protocol        int
	runtime         string
	platform        string
	currentUpdateID string
	embeddedID      string
	wantsSignature  bool
}

func parseRequest(r *http.Request) (request, int, string) {
	h := r.Header
	req := request{
		runtime:         h.Get("expo-runtime-version"),
		platform:        h.Get("expo-platform"),
		currentUpdateID: strings.ToLower(h.Get("expo-current-update-id")),
		embeddedID:      strings.ToLower(h.Get("expo-embedded-update-id")),
		wantsSignature:  h.Get("expo-expect-signature") != "",
	}
	if v := h.Get("expo-protocol-version"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1 {
			return req, http.StatusNotAcceptable, "expo-protocol-version must be 0 or 1"
		}
		req.protocol = n
	}
	if err := checkTarget(req.runtime, req.platform); err != nil {
		return req, http.StatusBadRequest, err.Error()
	}
	if !acceptsMultipart(h.Get("accept")) {
		return req, http.StatusNotAcceptable, "this server answers with multipart/mixed"
	}
	return req, 0, ""
}

func acceptsMultipart(accept string) bool {
	if accept == "" {
		return true
	}
	for _, part := range strings.Split(accept, ",") {
		media, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		switch strings.ToLower(strings.TrimSpace(media)) {
		case "multipart/mixed", "multipart/*", "*/*":
			return true
		}
	}
	return false
}

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	req, status, msg := parseRequest(r)
	if status != 0 {
		http.Error(w, msg, status)
		return
	}
	setProtocolHeaders(w)
	p, err := readPointer(r.Context(), s.store, req.runtime, req.platform)
	if errors.Is(err, ErrNotFound) {
		w.WriteHeader(http.StatusNoContent) // nothing published for this runtime
		return
	}
	if err != nil {
		s.fail(w, "reading the pointer", err)
		return
	}
	part, err := s.choose(r, req, p)
	if err != nil {
		s.fail(w, "reading the update", err)
		return
	}
	if part.name == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if req.wantsSignature && part.doc.Signature == "" {
		s.fail(w, "serving the update", errors.New("the stored "+part.name+" is not signed"))
		return
	}
	writeMultipart(w, part)
}

// choose picks the one part the app gets: the update's manifest, a rollback
// directive, a noUpdateAvailable directive, or nothing (protocol 0 knows no
// directives).
func (s *Server) choose(r *http.Request, req request, p Pointer) (responsePart, error) {
	noUpdate := responsePart{name: "directive", doc: p.NoUpdate}
	if p.Kind == PointerEmbedded {
		switch {
		case req.protocol == 0:
			return responsePart{}, nil
		case req.embeddedID != "" && req.currentUpdateID == req.embeddedID:
			return noUpdate, nil
		}
		return responsePart{name: "directive", doc: *p.Rollback}, nil
	}
	if req.protocol == 1 && req.currentUpdateID == p.UpdateID {
		return noUpdate, nil
	}
	var doc Signed
	if err := readJSON(r.Context(), s.store, updateKey(req.runtime, req.platform, p.UpdateID), &doc); err != nil {
		return responsePart{}, err
	}
	if err := checkPlatform(doc, req.platform); err != nil {
		return responsePart{}, err
	}
	return responsePart{name: "manifest", doc: doc}, nil
}

// checkPlatform refuses a manifest whose signed body names another
// platform, or none: one placed under the wrong platform in the bucket
// would otherwise pass the app's signature check.
func checkPlatform(doc Signed, platform string) error {
	var m struct {
		Metadata map[string]string `json:"metadata"`
	}
	if err := json.Unmarshal([]byte(doc.Body), &m); err != nil {
		return fmt.Errorf("the stored manifest cannot be read: %w", err)
	}
	if got := m.Metadata[MetadataPlatform]; got != platform {
		return fmt.Errorf("the stored manifest is for platform %q, not %q", got, platform)
	}
	return nil
}

func setProtocolHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("expo-protocol-version", "1")
	h.Set("expo-sfv-version", "0")
	h.Set("Cache-Control", "private, max-age=0")
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !assetKeyPattern.MatchString(key) {
		http.NotFound(w, r)
		return
	}
	obj, err := s.store.Get(r.Context(), assetKey(key))
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "reading an asset", err)
		return
	}
	defer obj.Body.Close()
	h := w.Header()
	ct := obj.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	// Assets are named by their content, so a URL never changes meaning.
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	if obj.Size >= 0 {
		h.Set("Content-Length", strconv.FormatInt(obj.Size, 10))
	}
	if _, err := io.Copy(w, obj.Body); err != nil {
		s.log.Warn("updates: sending an asset stopped", "key", key, "err", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, doing string, err error) {
	s.log.Error("updates: "+doing+" failed", "err", err)
	w.Header().Set("Cache-Control", "no-store") // the manifest's headers are set already
	http.Error(w, "the update service could not answer; try again later", http.StatusBadGateway)
}
