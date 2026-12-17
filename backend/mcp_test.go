package backend

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/topi314/wrapped/internal/otel"
)

// A PNG of one pixel, smaller than every limit.
var tinyPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")

func connectMCP(t *testing.T, web string, caps *mcp.ClientCapabilities, manual bool) *mcp.ClientSession {
	t.Helper()
	opts := &mcp.ClientOptions{Capabilities: caps}
	if manual {
		opts.MultiRoundTrip = &mcp.MultiRoundTripOptions{Disabled: true}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, opts)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: web + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// call runs a tool and returns its answer as JSON, failing the test when it reports an error unless failing is set.
func call(t *testing.T, session *mcp.ClientSession, name string, args any, failing bool) map[string]any {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError != failing {
		t.Fatalf("%s: error %v, want %v: %s", name, res.IsError, failing, text)
	}
	if failing {
		return map[string]any{"error": text}
	}
	var answer map[string]any
	if err = json.Unmarshal([]byte(text), &answer); err != nil {
		t.Fatalf("%s: %v in %s", name, err, text)
	}
	return answer
}

func toolNames(t *testing.T, session *mcp.ClientSession) []string {
	t.Helper()
	list, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(list.Tools))
	for i, tool := range list.Tools {
		names[i] = tool.Name
	}
	return names
}

var linkPattern = regexp.MustCompile(`/edit/(\w+)#(\w+)$`)

func TestMCP(t *testing.T) {
	s, web := newTestServer(t, nil)
	session := connectMCP(t, web.URL, nil, false)

	if names := toolNames(t, session); strings.Contains(strings.Join(names, ","), uploadFileTool) {
		t.Fatalf("upload_file is listed without the extension: %v", names)
	}
	guide, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_guide"})
	if err != nil || !strings.Contains(guide.Content[0].(*mcp.TextContent).Text, "## cover") {
		t.Fatalf("guide: %v", err)
	}

	made := call(t, session, "create_wrapped", map[string]any{
		"title": "Our year", "design": "creatures", "preset": "fire",
		"slides": []any{
			map[string]any{"layout": "cover", "data": map[string]any{"big": 2026, "name": "The club"}},
			map[string]any{"layout": "list", "data": map[string]any{"title": "Top 3", "items": []any{map[string]any{"label": "Alex", "value": "12"}}}},
			map[string]any{"layout": "free", "data": map[string]any{"blocks": []any{map[string]any{"type": "text", "text": "Hi", "x": 0.5}}}},
		},
	}, false)
	link := made["edit_link"].(string)
	match := linkPattern.FindStringSubmatch(link)
	if match == nil || !strings.HasPrefix(link, "https://wrapped.example/edit/") {
		t.Fatalf("edit link %q", link)
	}
	id, token := match[1], match[2]
	slides := made["slides"].([]any)
	if len(slides) != 3 {
		t.Fatalf("slides %v", slides)
	}
	cover := slides[0].(map[string]any)["id"].(string)

	// The editor's view: it gets every change as an event.
	events := watchEvents(t, web.URL, id, token)
	if v := <-events; v.Version != 1 {
		t.Fatalf("first event %+v", v)
	}

	call(t, session, "update_slide", map[string]any{"edit_link": link, "slide_id": cover, "data": map[string]any{"kicker": "Our big year"}}, false)
	if v := <-events; v.Version != 2 {
		t.Fatalf("event after a change %+v", v)
	}
	project := request(t, http.MethodGet, web.URL+"/api/projects/"+id, token, nil, http.StatusOK)
	stored := project["draft"].(map[string]any)
	data := stored["slides"].([]any)[0].(map[string]any)["data"].(map[string]any)
	if data["kicker"] != "Our big year" || data["big"] != "2026" || data["name"] != "The club" || data["shape"] != "round" || data["image"] != nil {
		t.Fatalf("cover data %v", data)
	}
	if theme := stored["theme"].(map[string]any); theme["design"] != "creatures" || theme["preset"] != "fire" || stored["title"] != "Our year" {
		t.Fatalf("theme %v", theme)
	}

	// Mistakes come back as messages the AI can act on.
	for _, bad := range []map[string]any{
		{"edit_link": link, "slide_id": cover, "data": map[string]any{"colour": "red"}},
		{"edit_link": link, "slide_id": cover, "data": map[string]any{"image": "photo-00000000-0000-4000-8000-000000000000"}},
		{"edit_link": link, "slide_id": "nope", "data": map[string]any{}},
		{"edit_link": strings.Replace(link, token, strings.Repeat("A", len(token)), 1), "slide_id": cover},
		{"edit_link": link, "slide_id": cover, "data": map[string]any{"kicker": strings.Repeat("x", 41)}},
	} {
		if answer := call(t, session, "update_slide", bad, true); !strings.Contains(answer["error"].(string), " ") {
			t.Fatalf("unclear error %v", answer)
		}
	}

	added := call(t, session, "add_slides", map[string]any{"edit_link": link, "after": "start", "slides": []any{
		map[string]any{"layout": "text", "data": map[string]any{"title": "Hello", "style": "quote", "text": "Hi"}, "seconds": 8, "transition": "portal"},
	}}, false)
	first := added["slides"].([]any)[0].(map[string]any)
	if first["title"] != "Hello" {
		t.Fatalf("added at the start: %v", added)
	}
	moved := call(t, session, "move_slides", map[string]any{"edit_link": link, "slide_ids": []string{first["id"].(string)}, "after": cover}, false)
	if moved["slides"].([]any)[1].(map[string]any)["id"] != first["id"] {
		t.Fatalf("moved %v", moved)
	}
	removed := call(t, session, "remove_slides", map[string]any{"edit_link": link, "slide_ids": []string{first["id"].(string)}}, false)
	if len(removed["slides"].([]any)) != 3 {
		t.Fatalf("removed %v", removed)
	}
	call(t, session, "update_wrapped", map[string]any{"edit_link": link, "design": "glow", "colors": map[string]any{"highlight": "#FF8800"}, "music": map[string]any{"source": "track", "track": "Victory lap"}, "seconds": 6}, false)
	call(t, session, "update_wrapped", map[string]any{"edit_link": link, "design": "pokemon"}, true)

	// The editor saves at the same time: both changes stay, one after the other.
	draft := request(t, http.MethodGet, web.URL+"/api/projects/"+id, token, nil, http.StatusOK)
	saved := request(t, http.MethodPut, web.URL+"/api/projects/"+id, token, map[string]any{"version": draft["version"], "draft": draft["draft"]}, http.StatusOK)
	got := call(t, session, "get_wrapped", map[string]any{"edit_link": link}, false)
	if got["version"].(float64) != saved["version"].(float64) {
		t.Fatalf("versions %v %v", got["version"], saved["version"])
	}
	if theme := got["wrapped"].(map[string]any)["theme"].(map[string]any); theme["highlight"] != "#ff8800" || theme["design"] != "glow" {
		t.Fatalf("theme after update %v", theme)
	}

	// An upload link takes one file, and its id works in slides.
	uploaded := call(t, session, "get_upload_link", map[string]any{"edit_link": link}, false)
	url := uploaded["upload_url"].(string)
	url = web.URL + url[strings.Index(url, "/api/"):]
	file := request(t, http.MethodPut, url, "", tinyPNG, http.StatusCreated)
	request(t, http.MethodPut, url, "", tinyPNG, http.StatusNotFound)
	call(t, session, "update_slide", map[string]any{"edit_link": link, "slide_id": cover, "data": map[string]any{"image": file["id"]}}, false)

	// Downloads never reach the server's own network, but work from public addresses.
	images := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(tinyPNG) }))
	defer images.Close()
	s.fetchAnyPort = true
	if answer := call(t, session, "add_file_from_url", map[string]any{"edit_link": link, "url": images.URL + "/a.png"}, true); !strings.Contains(answer["error"].(string), "public internet") {
		t.Fatalf("private download: %v", answer)
	}
	pool := x509.NewCertPool()
	pool.AddCert(images.Certificate())
	s.fetchClient = newFetchClient(true, &tls.Config{RootCAs: pool})
	fetched := call(t, session, "add_file_from_url", map[string]any{"edit_link": link, "url": images.URL + "/a.png"}, false)
	if fetched["kind"] != "picture" {
		t.Fatalf("download %v", fetched)
	}
	s.fetchAnyPort = false
	for _, bad := range []string{"http://example.com/a.png", "https://example.com:8443/a.png", "https://user@example.com/a.png"} {
		call(t, session, "add_file_from_url", map[string]any{"edit_link": link, "url": bad}, true)
	}
}

func TestMCPFileExtension(t *testing.T) {
	_, web := newTestServer(t, nil)
	plain := connectMCP(t, web.URL, nil, false)
	link := call(t, plain, "create_wrapped", map[string]any{"title": "Files"}, false)["edit_link"].(string)

	caps := &mcp.ClientCapabilities{Extensions: map[string]any{filesExtension: map[string]any{"upload": map[string]any{}}}}
	session := connectMCP(t, web.URL, caps, true)
	if names := toolNames(t, session); !strings.Contains(strings.Join(names, ","), uploadFileTool) {
		t.Fatalf("upload_file isn't listed with the extension: %v", names)
	}

	// Inline, in the call itself.
	inline := call(t, session, uploadFileTool, map[string]any{"edit_link": link, "file": map[string]any{
		"id": "f1", "name": "a.png", "mimeType": "image/png", "size": len(tinyPNG), "data": base64.StdEncoding.EncodeToString(tinyPNG),
	}}, false)
	if !strings.HasPrefix(inline["id"].(string), "photo-") {
		t.Fatalf("inline %v", inline)
	}

	// Out of band: an upload request, the transfer, then the retry with the state.
	args := map[string]any{"edit_link": link, "file": map[string]any{"id": "f2", "name": "b.png", "mimeType": "image/png", "size": len(tinyPNG)}}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: uploadFileTool, Arguments: args})
	if err != nil || !res.NeedsInput() || res.RequestState == "" {
		t.Fatalf("upload request: %v %+v", err, res)
	}
	targets := res.Meta[filesExtension].(map[string]any)["uploads"].([]any)
	target := targets[0].(map[string]any)
	if target["fileId"] != "f2" || target["credentials"] != "omit" {
		t.Fatalf("target %v", target)
	}
	url := target["url"].(string)
	url = web.URL + url[strings.Index(url, "/api/"):]

	// Retrying before the file arrived doesn't run the tool.
	early, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: uploadFileTool, Arguments: args, RequestState: res.RequestState})
	if err != nil || !early.IsError {
		t.Fatalf("retry without the file: %v %+v", err, early)
	}
	request(t, http.MethodPut, url, "", append(tinyPNG, 0), http.StatusBadRequest)
	request(t, http.MethodPut, url, "", tinyPNG, http.StatusCreated)
	done, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: uploadFileTool, Arguments: args, RequestState: res.RequestState})
	if err != nil || done.IsError {
		t.Fatalf("retry: %v %+v", err, done)
	}
	// Other arguments with the same state are refused.
	args["edit_link"] = link + "x"
	if _, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: uploadFileTool, Arguments: args, RequestState: res.RequestState}); err == nil {
		t.Fatal("a changed retry was accepted")
	}
}

func watchEvents(t *testing.T, web string, id string, token string) <-chan projectEvent {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, web+"/api/projects/"+id+"/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events: %v %v", err, res)
	}
	ch := make(chan projectEvent, 10)
	go func() {
		defer res.Body.Close()
		lines := bufio.NewScanner(res.Body)
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				var event projectEvent
				_ = json.Unmarshal([]byte(data), &event)
				ch <- event
			}
		}
	}()
	return withTimeout(t, ch)
}

// withTimeout fails the test when an event takes too long.
func withTimeout(t *testing.T, in <-chan projectEvent) <-chan projectEvent {
	out := make(chan projectEvent)
	go func() {
		for {
			select {
			case e := <-in:
				out <- e
			case <-time.After(5 * time.Second):
				t.Error("no event within 5 seconds")
				close(out)
				return
			}
		}
	}()
	return out
}

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.20.0.2": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "::1": false, "fd00::1": false, "fe80::1": false, "::ffff:127.0.0.1": false,
		"64:ff9b::a00:1": false, "224.0.0.1": false,
	} {
		if got := isPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("isPublic(%s) = %v, want %v", addr, got, want)
		}
	}
}

var _ = bytes.NewReader
var _ = io.Discard

// The stream of events turns off the read timeout of the server, also through the wrappers of production.
func TestEventsCanStayOpen(t *testing.T) {
	var err error
	handler := otel.Handler(securityHeaders(gzipJSON(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		err = http.NewResponseController(w).SetReadDeadline(time.Time{})
	}))), "test")
	web := httptest.NewServer(handler)
	defer web.Close()
	res, getErr := http.Get(web.URL)
	if getErr != nil {
		t.Fatal(getErr)
	}
	_ = res.Body.Close()
	if err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
}
