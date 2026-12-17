package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/topi314/wrapped/internal/db"
)

// newTestServer needs a database, for example the one of compose.yml: WRAPPED_TEST_DATABASE=localhost:5432 go test ./...
// Without it the test is skipped. It uses a database of its own there, so it never touches the projects of the app.
func newTestServer(t *testing.T, change func(*Config)) (*Server, *httptest.Server) {
	t.Helper()
	address := os.Getenv("WRAPPED_TEST_DATABASE")
	if address == "" {
		t.Skip("WRAPPED_TEST_DATABASE is not set")
	}
	host, rawPort, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Backend.PublicURL = "https://wrapped.example"
	cfg.Backend.DataDir = t.TempDir()
	cfg.Backend.AdminToken = "admin-secret"
	cfg.Database = db.Config{Host: host, Port: port, Username: "wrapped", Password: "password", Database: testDatabase, SSLMode: "disable"}
	createTestDatabase(t, address)
	cfg.Limits.TotalSize = 1_000_000
	if change != nil {
		change(&cfg)
	}
	s, err := New(cfg, "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	handler, err := s.routes()
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return s, web
}

const testDatabase = "wrapped_test"

func createTestDatabase(t *testing.T, address string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, "postgres://wrapped:password@"+address+"/wrapped?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var exists bool
	if err = conn.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", testDatabase).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		return
	}
	if _, err = conn.Exec(ctx, "CREATE DATABASE "+testDatabase); err != nil {
		t.Fatal(err)
	}
}

func request(t *testing.T, method string, url string, token string, body any, want int) map[string]any {
	t.Helper()
	var reader io.Reader
	switch body := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(body)
	default:
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	content, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		t.Fatalf("%s %s = %d %s, want %d", method, url, res.StatusCode, content, want)
	}
	var answer map[string]any
	_ = json.Unmarshal(content, &answer)
	return answer
}

func testDraft(title string, text string) map[string]any {
	return map[string]any{"title": title, "slides": []any{map[string]any{"layout": "text", "data": map[string]any{"text": text}}}}
}

func create(t *testing.T, web string, text string) (string, string) {
	t.Helper()
	made := request(t, http.MethodPost, web+"/api/projects", "", map[string]any{"draft": testDraft("My year", text)}, http.StatusCreated)
	return made["id"].(string), made["token"].(string)
}

var (
	jpeg = append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), make([]byte, 2000)...)
	mp3  = append([]byte("ID3\x04\x00\x00"), make([]byte, 2000)...)
)

const (
	photoID = "photo-0a1b2c3d-0000-4000-8000-000000000001"
	songID  = "song-0a1b2c3d-0000-4000-8000-000000000002"
)

func TestProjectLifecycle(t *testing.T) {
	_, web := newTestServer(t, nil)
	id, token := create(t, web.URL, "first")
	project := web.URL + "/api/projects/" + id
	share := web.URL + "/api/shares/" + id

	// Only the edit link gets in.
	request(t, http.MethodGet, project, "", nil, http.StatusNotFound)
	request(t, http.MethodGet, project, token+"x", nil, http.StatusNotFound)
	request(t, http.MethodPut, project, "wrong", map[string]any{"version": 1, "draft": testDraft("x", "x")}, http.StatusNotFound)
	request(t, http.MethodDelete, project, "wrong", nil, http.StatusNotFound)
	request(t, http.MethodGet, project, token, nil, http.StatusOK)

	// A version somebody else replaced can't be saved over.
	if saved := request(t, http.MethodPut, project, token, map[string]any{"version": 1, "draft": testDraft("My year", "second")}, http.StatusOK); saved["version"] != 2.0 {
		t.Fatalf("version = %v, want 2", saved["version"])
	}
	request(t, http.MethodPut, project, token, map[string]any{"version": 1, "draft": testDraft("My year", "late")}, http.StatusConflict)
	request(t, http.MethodPut, project, token, map[string]any{"version": 2, "draft": map[string]any{"no": "slides"}}, http.StatusBadRequest)
	request(t, http.MethodPut, project, token, map[string]any{"version": 2, "draft": testDraft("My year", "zero \x00")}, http.StatusBadRequest)

	// Nobody sees the draft, and later changes only show after publishing again.
	request(t, http.MethodGet, share, "", nil, http.StatusNotFound)
	request(t, http.MethodPost, project+"/publish", token, map[string]any{"version": 1}, http.StatusConflict)
	request(t, http.MethodPost, project+"/publish", token, map[string]any{"version": 2, "poster": []byte("<svg>")}, http.StatusBadRequest)
	request(t, http.MethodPost, project+"/publish", token, map[string]any{"version": 2, "poster": jpeg}, http.StatusOK)
	request(t, http.MethodPut, project, token, map[string]any{"version": 2, "draft": testDraft("My year", "third")}, http.StatusOK)
	if shown, _ := json.Marshal(request(t, http.MethodGet, share, "", nil, http.StatusOK)); !bytes.Contains(shown, []byte("second")) || bytes.Contains(shown, []byte("third")) {
		t.Fatalf("share shows the wrong version: %s", shown)
	}
	request(t, http.MethodGet, share+"/poster", "", nil, http.StatusOK)

	request(t, http.MethodDelete, project+"/publish", token, nil, http.StatusNoContent)
	request(t, http.MethodGet, share, "", nil, http.StatusNotFound)
	request(t, http.MethodGet, share+"/poster", "", nil, http.StatusNotFound)

	request(t, http.MethodDelete, project, token, nil, http.StatusNoContent)
	request(t, http.MethodGet, project, token, nil, http.StatusNotFound)
}

func TestAssets(t *testing.T) {
	s, web := newTestServer(t, func(cfg *Config) {
		cfg.Limits.ImageSize = 1
		cfg.Limits.AudioSize = 1
		cfg.Limits.ProjectSize = 1
	})
	id, token := create(t, web.URL, photoID)
	assets := web.URL + "/api/projects/" + id + "/assets/"
	public := web.URL + "/api/assets/" + id + "/"

	request(t, http.MethodPut, assets+photoID, "", jpeg, http.StatusNotFound)
	request(t, http.MethodPut, assets+photoID, token, jpeg, http.StatusCreated)
	request(t, http.MethodPut, assets+photoID, token, jpeg, http.StatusNoContent)
	request(t, http.MethodPut, assets+songID, token, mp3, http.StatusCreated)

	other := "photo-0a1b2c3d-0000-4000-8000-000000000003"
	for _, refused := range []string{"<svg xmlns='http://www.w3.org/2000/svg'><script/></svg>", "<!doctype html><script>alert(1)</script>", "", string(mp3)} {
		request(t, http.MethodPut, assets+other, token, []byte(refused), http.StatusUnsupportedMediaType)
	}
	request(t, http.MethodPut, assets+"song-0a1b2c3d-0000-4000-8000-000000000003", token, jpeg, http.StatusUnsupportedMediaType)
	request(t, http.MethodPut, assets+"..%2Fescape", token, jpeg, http.StatusBadRequest)
	request(t, http.MethodPut, assets+other, token, append(bytes.Clone(jpeg), make([]byte, 1<<20)...), http.StatusRequestEntityTooLarge)
	request(t, http.MethodPut, assets+other, token, append(bytes.Clone(jpeg), make([]byte, 1<<20-3000)...), http.StatusInsufficientStorage)
	if files, _ := filepath.Glob(filepath.Join(s.Config.Backend.DataDir, id, "*")); len(files) != 2 {
		t.Fatalf("refused uploads left files behind: %v", files)
	}

	req, _ := http.NewRequest(http.MethodGet, public+songID, nil)
	req.Header.Set("Range", "bytes=0-9")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || res.Header.Get("Content-Type") != "audio/mpeg" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("asset = %d %v", res.StatusCode, res.Header)
	}

	// The draft mentions the picture but not the song, which goes once it is old enough.
	if err = s.cleanup(context.Background(), time.Now().Add(unusedAssetAge-time.Hour)); err != nil {
		t.Fatal(err)
	}
	request(t, http.MethodGet, public+songID, "", nil, http.StatusOK)
	if err = s.cleanup(context.Background(), time.Now().Add(unusedAssetAge+time.Hour)); err != nil {
		t.Fatal(err)
	}
	request(t, http.MethodGet, public+songID, "", nil, http.StatusNotFound)
	request(t, http.MethodGet, public+photoID, "", nil, http.StatusOK)

	// A takedown removes the files too.
	request(t, http.MethodDelete, web.URL+"/api/admin/projects/"+id, "wrong", nil, http.StatusNotFound)
	request(t, http.MethodDelete, web.URL+"/api/admin/projects/"+id, "admin-secret", nil, http.StatusNoContent)
	request(t, http.MethodGet, public+photoID, "", nil, http.StatusNotFound)
	if _, err = os.Stat(filepath.Join(s.Config.Backend.DataDir, id)); !os.IsNotExist(err) {
		t.Fatalf("the files are still there: %v", err)
	}
}

// countingReader counts what was read of it.
type countingReader struct {
	io.Reader
	read int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.read += n
	return n, err
}

// A browser only shows the answer to an upload when everything it sends is read.
func TestUploadsAreReadToTheEnd(t *testing.T) {
	s, web := newTestServer(t, nil)
	id, token := create(t, web.URL, photoID)
	handler, err := s.routes()
	if err != nil {
		t.Fatal(err)
	}
	song := append(bytes.Clone(mp3), make([]byte, 3<<20)...)
	for _, test := range []struct {
		name  string
		token string
		want  int
	}{{"new", token, http.StatusCreated}, {"there already", token, http.StatusNoContent}, {"wrong link", "wrong", http.StatusNotFound}} {
		body := &countingReader{Reader: bytes.NewReader(song)}
		r := httptest.NewRequest(http.MethodPut, "/api/projects/"+id+"/assets/"+songID, body)
		r.Header.Set("Authorization", "Bearer "+test.token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != test.want || body.read != len(song) {
			t.Errorf("%s = %d after %d of %d bytes, want %d", test.name, rec.Code, body.read, len(song), test.want)
		}
	}
}

func TestCleanupKeepsPublished(t *testing.T) {
	s, web := newTestServer(t, nil)
	draftID, draftToken := create(t, web.URL, "draft")
	publishedID, publishedToken := create(t, web.URL, "published")
	request(t, http.MethodPost, web.URL+"/api/projects/"+publishedID+"/publish", publishedToken, map[string]any{"version": 1}, http.StatusOK)

	if err := s.cleanup(context.Background(), time.Now().AddDate(0, 0, 179)); err != nil {
		t.Fatal(err)
	}
	request(t, http.MethodGet, web.URL+"/api/projects/"+draftID, draftToken, nil, http.StatusOK)
	if err := s.cleanup(context.Background(), time.Now().AddDate(0, 0, 181)); err != nil {
		t.Fatal(err)
	}
	request(t, http.MethodGet, web.URL+"/api/projects/"+draftID, draftToken, nil, http.StatusNotFound)
	request(t, http.MethodGet, web.URL+"/api/projects/"+publishedID, publishedToken, nil, http.StatusOK)
	request(t, http.MethodGet, web.URL+"/api/shares/"+publishedID, "", nil, http.StatusOK)
}

func TestCreateLimit(t *testing.T) {
	_, web := newTestServer(t, func(cfg *Config) { cfg.Limits.ProjectsPerHour = 2 })
	create(t, web.URL, "1")
	create(t, web.URL, "2")
	request(t, http.MethodPost, web.URL+"/api/projects", "", map[string]any{"draft": testDraft("x", "3")}, http.StatusTooManyRequests)
}

func TestClientAddr(t *testing.T) {
	s := &Server{Config: Config{Backend: BackendConfig{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}}}
	for _, test := range []struct{ remote, forwarded, want string }{
		{"1.2.3.4:5", "", "1.2.3.4"},
		// Only a trusted proxy may name somebody else.
		{"1.2.3.4:5", "9.9.9.9", "1.2.3.4"},
		{"10.0.0.1:5", "9.9.9.9", "9.9.9.9"},
		// What the client itself sent comes first and doesn't count.
		{"10.0.0.1:5", "6.6.6.6, 9.9.9.9", "9.9.9.9"},
		{"10.0.0.1:5", "6.6.6.6, 9.9.9.9, 10.0.0.2", "9.9.9.9"},
		{"10.0.0.1:5", "nonsense", "10.0.0.1"},
		{"[::ffff:1.2.3.4]:5", "", "1.2.3.4"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = test.remote
		if test.forwarded != "" {
			r.Header.Set("X-Forwarded-For", test.forwarded)
		}
		if got := s.clientAddr(r).String(); got != test.want {
			t.Errorf("clientAddr(%q, %q) = %s, want %s", test.remote, test.forwarded, got, test.want)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	s := &Server{Config: Config{Backend: BackendConfig{PublicURL: "https://wrapped.example"}}}
	handler := s.sameOrigin(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for origin, want := range map[string]int{"": 200, "https://wrapped.example": 200, "http://backend:8080": 200, "https://evil.example": 403, "null": 403} {
		r := httptest.NewRequest(http.MethodPost, "http://backend:8080/api/projects", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("origin %q = %d, want %d", origin, rec.Code, want)
		}
	}
}

func TestWithPreview(t *testing.T) {
	page := `<html><head><title>Wrapped</title><meta name="viewport" content="x"><meta name="theme-color" content="#131218" media="(prefers-color-scheme: dark)"><meta name="description" content="general"><meta property="og:title" content="Wrapped"></head><body><title>svg</title></body></html>`
	got := withPreview(page, preview{
		Title:       `"><script>alert(1)</script>$1`,
		Description: "3 slides. Tap to watch.",
		URL:         "https://wrapped.example/s/abc",
		Image:       "https://wrapped.example/p?v=1&x=2",
		Color:       "#d4f07a",
	})
	for _, bad := range []string{"<script>", `content="general"`, "<title>Wrapped</title>", `content="#131218"`} {
		if strings.Contains(got, bad) {
			t.Errorf("page still has %q: %s", bad, got)
		}
	}
	for _, want := range []string{`name="viewport"`, `og:url" content="https://wrapped.example/s/abc"`, `&lt;script&gt;alert(1)&lt;/script&gt;$1`, "v=1&amp;x=2", "<body><title>svg</title>", `name="theme-color" content="#d4f07a"`, `og:description" content="3 slides. Tap to watch."`} {
		if !strings.Contains(got, want) {
			t.Errorf("page is missing %q: %s", want, got)
		}
	}
	plain := withPreview(page, preview{Title: "x", URL: "y", Color: `red"><script>`})
	if strings.Contains(plain, "og:image") {
		t.Error("a page without a picture has one")
	}
	if !strings.Contains(plain, `content="#131218"`) || strings.Contains(plain, "<script>") {
		t.Errorf("a wrapped without a valid color changed the colors of the site: %s", plain)
	}
}

func TestDescribe(t *testing.T) {
	for _, test := range []struct {
		slides, seconds int
		music           bool
		want            string
	}{
		{0, 0, false, "Tap to watch this wrapped."},
		{1, 5, false, "1 slide, 5 seconds. Tap to watch."},
		{9, 45, true, "9 slides, 45 seconds, with music. Tap to watch."},
		{12, 60, true, "12 slides, about 1 minute, with music. Tap to watch."},
		{30, 150, false, "30 slides, about 3 minutes. Tap to watch."},
	} {
		if got := describe(test.slides, test.seconds, test.music); got != test.want {
			t.Errorf("describe(%d, %d, %v) = %q, want %q", test.slides, test.seconds, test.music, got, test.want)
		}
	}
}

func TestDetectType(t *testing.T) {
	for name, test := range map[string]struct {
		head  string
		audio bool
		want  string
	}{
		"jpeg":          {"\xff\xd8\xff\xe0", false, "image/jpeg"},
		"mp3 with tags": {"ID3\x04", true, "audio/mpeg"},
		"mp3 without":   {"\xff\xfb\x90\x64", true, "audio/mpeg"},
		"aac":           {"\xff\xf1\x50\x80", true, "audio/aac"},
		"flac":          {"fLaC\x00\x00", true, "audio/flac"},
		"m4a":           {"\x00\x00\x00\x20ftypM4A \x00", true, "audio/mp4"},
		"ogg":           {"OggS\x00\x02", true, "audio/ogg"},
		"wav":           {"RIFF\x00\x00\x00\x00WAVEfmt ", true, "audio/wav"},
		"html":          {"<!doctype html>", true, "text/html; charset=utf-8"},
	} {
		if got := detectType([]byte(test.head), test.audio); got != test.want {
			t.Errorf("%s = %s, want %s", name, got, test.want)
		}
	}
}

func TestNewID(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := newID()
		if len(id) != idLength || seen[id] {
			t.Fatalf("bad id %q", id)
		}
		seen[id] = true
	}
}
