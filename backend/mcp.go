package backend

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/topi314/tint"
)

const mcpInstructions = `This server makes "wrapped" stories, like a year in review: slides with numbers, lists, pictures and text that people swipe through or save as a video.

How to work with it:
1. Call get_guide once. It lists the layouts with their fields, the designs, transitions, fonts and music.
2. Call create_wrapped, ideally with all slides at once. Give the user the edit link right away: they can open it in a browser and watch every later change live.
3. Change things with add_slides, update_slide, move_slides, remove_slides and update_wrapped. Every call works on the newest version, also when the user edits at the same time.
4. Pictures and songs: add_file_from_url for files on the web, upload_file when your app can attach files, or get_upload_link when you can run commands. Then use the id you get in the slides.

The edit link is a secret: whoever has it can change and delete the wrapped. Pass it on only to the user. Publishing is done by the user in the editor, with the Share button.`

// editLinkPattern finds the project and the secret in an edit link like https://wrapped.topi.wtf/edit/<id>#<token>.
var editLinkPattern = regexp.MustCompile(`(?:^|/edit/)([23456789a-zA-Z]{10})#([A-Z2-7]{16,64})$`)

// project returns the project an edit link belongs to. The answer is the same for a wrong secret and a missing project.
func (s *Server) projectOf(ctx context.Context, link string) (string, error) {
	link = strings.TrimSpace(link)
	match := editLinkPattern.FindStringSubmatch(link)
	if match == nil {
		return "", errors.New("this isn't a complete edit link. It looks like https://wrapped.topi.wtf/edit/<id>#<secret>, with the part after the #")
	}
	hash, err := s.Database.GetEditTokenHash(ctx, match[1])
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("failed to check the edit link: %w", err)
	}
	if err != nil || subtle.ConstantTimeCompare(hash, hashToken(match[2])) != 1 {
		return "", errors.New("this edit link doesn't work. The wrapped was deleted or the link is incomplete")
	}
	return match[1], nil
}

func (s *Server) editLink(id string, token string) string {
	return fmt.Sprintf("%s/edit/%s#%s", s.Config.Backend.PublicURL, id, token)
}

// toolResult answers with JSON for the AI. Tools with typed answers return those instead, see mcpschema.go.
func toolResult(v any) *mcp.CallToolResult {
	data, _ := json.MarshalIndent(v, "", " ")
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}
}

// toolError reports a mistake the AI can fix. Errors of the server itself are logged and kept vague.
func toolError(ctx context.Context, err error) *mcp.CallToolResult {
	var problem *uploadProblem
	message := err.Error()
	switch {
	case errors.As(err, &problem), errors.Is(err, errProjectGone):
	case isBadText(err):
		message = badText
	case isUserError(err):
	default:
		slog.ErrorContext(ctx, "an MCP tool failed", tint.Err(err))
		message = "Something went wrong on the server, please try again"
	}
	r := &mcp.CallToolResult{}
	r.SetError(errors.New(message))
	return r
}

// userError marks errors of the checks, whose messages are for the AI.
type userError struct{ error }

func (e userError) Unwrap() error { return e.error }

func isUserError(err error) bool {
	var u userError
	return errors.As(err, &u)
}

func (s *Server) newMCPServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:       "wrapped",
		Title:      "Wrapped",
		Version:    s.Version,
		WebsiteURL: s.Config.Backend.PublicURL,
		Icons: []mcp.Icon{
			{Source: s.Config.Backend.PublicURL + "/apple-touch-icon.png", MIMEType: "image/png", Sizes: []string{"180x180"}},
			{Source: s.Config.Backend.PublicURL + "/favicon.png", MIMEType: "image/png", Sizes: []string{"64x64"}},
		},
	}, &mcp.ServerOptions{
		Instructions: mcpInstructions,
		Capabilities: &mcp.ServerCapabilities{
			Tools: &mcp.ToolCapabilities{},
			Extensions: map[string]any{
				filesExtension: map[string]any{"upload": map[string]any{}, "maxInlineBytes": maxInlineBytes},
			},
		},
	})
	// Every tool states all four hints, since some directories reject tools that leave one out.
	readOnly := hints(true, false, true, false)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_guide",
		InputSchema: inputSchema[guideInput](s.catalog),
		Title:       "Read the guide",
		Description: "Lists the layouts of slides with their fields, and the designs, color presets, transitions, fonts, music and languages. Read it before making a wrapped.",
		Annotations: readOnly,
	}, s.toolGuide)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_wrapped",
		InputSchema: inputSchema[createInput](s.catalog),
		Title:       "Create a wrapped",
		Description: "Creates a new wrapped and returns its edit link. Give the user the link: they open it in a browser to see it, watch your changes live, add pictures and share it.",
		Annotations: hints(false, false, false, false),
	}, s.toolCreate)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_wrapped",
		Title:       "Read a wrapped",
		Description: "Returns a wrapped as it is now, with the ids of its slides. Use it after the user changed things in the editor.",
		Annotations: readOnly,
	}, s.toolGet)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "add_slides",
		InputSchema: inputSchema[addSlidesInput](s.catalog),
		Title:       "Add slides",
		Description: "Adds slides, at the end or after a slide.",
		Annotations: hints(false, false, false, false),
	}, s.toolAddSlides)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_slide",
		InputSchema: inputSchema[updateSlideInput](s.catalog),
		Title:       "Change a slide",
		Description: "Changes one slide. Only the fields you send change, the others stay. Sending another layout keeps the fields both layouts have.",
		Annotations: hints(false, true, true, false),
	}, s.toolUpdateSlide)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "move_slides",
		Title:       "Move slides",
		Description: "Moves slides, in the order given, to the start or after another slide.",
		Annotations: hints(false, false, true, false),
	}, s.toolMoveSlides)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "remove_slides",
		Title:       "Remove slides",
		Description: "Removes slides. The user can still bring them back with undo in an open editor.",
		Annotations: hints(false, true, true, false),
	}, s.toolRemoveSlides)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_wrapped",
		InputSchema: inputSchema[updateWrappedInput](s.catalog),
		Title:       "Change the look and music",
		Description: "Changes the title, design, colors, font, transitions, seconds per slide, language or music of the whole wrapped.",
		Annotations: hints(false, true, true, false),
	}, s.toolUpdateWrapped)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "add_file_from_url",
		Title:       "Add a picture or song from the web",
		Description: "Downloads a picture (JPEG, PNG, WebP, GIF) or a song from an https address into the wrapped and returns its id, for the slides or the music. The address has to lead to the file itself.",
		Annotations: hints(false, false, false, true),
	}, s.toolAddFileFromURL)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_upload_link",
		Title:       "Get an upload link",
		Description: "Returns an address that takes one picture or song for the wrapped, for 15 minutes. For AIs that can run commands, like: curl -T photo.jpg <url>. The answer of the upload has the id for the slides.",
		Annotations: hints(false, false, false, false),
	}, s.toolUploadLink)
	s.addUploadFileTool(server)
	// The file tool only makes sense for apps that can send files, see filterFileTools.
	server.AddReceivingMiddleware(filterFileTools)
	return server
}

func ptr[T any](v T) *T { return &v }

// hints sets all four tool annotations explicitly.
func hints(readOnly, destructive, idempotent, openWorld bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    readOnly,
		DestructiveHint: ptr(destructive),
		IdempotentHint:  idempotent,
		OpenWorldHint:   ptr(openWorld),
	}
}

// mcpHandler serves MCP at /mcp. Without sessions every request stands on its own, so restarts and deploys don't
// disturb anybody.
func (s *Server) mcpHandler() http.Handler {
	server := s.newMCPServer()
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: maxInlineBytes*4/3 + 1<<20,
	})
	return withCORS(s.withClientAddr(handler))
}

// withCORS lets MCP clients in browsers connect. There are no cookies, so other sites gain nothing from it.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Expose-Headers", "Mcp-Session-Id, Mcp-Protocol-Version")
		if r.Method == http.MethodOptions {
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "*")
			h.Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type guideInput struct {
	Topic string `json:"topic,omitempty" jsonschema:"layouts for the slides, looks for designs, transitions, fonts, music and languages, or empty for everything"`
}

func (s *Server) toolGuide(_ context.Context, _ *mcp.CallToolRequest, in guideInput) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s.guide(in.Topic)}}}, nil, nil
}

type createInput struct {
	Title    string       `json:"title" jsonschema:"the name of the wrapped"`
	Language string       `json:"language,omitempty" jsonschema:"language of the texts the designs write themselves, en if empty"`
	Design   string       `json:"design,omitempty" jsonschema:"a design from the guide, glow if empty"`
	Preset   string       `json:"preset,omitempty" jsonschema:"a color preset of the design"`
	Slides   []slideInput `json:"slides,omitempty" jsonschema:"the slides, in order. The first is usually a cover"`
}

func (s *Server) toolCreate(ctx context.Context, req *mcp.CallToolRequest, in createInput) (*mcp.CallToolResult, *createOutput, error) {
	if !s.mcpCreates.allow(mcpClientAddr(ctx)) {
		return toolError(ctx, userError{errors.New("a lot of wrappeds were created from here, please try again later")}), nil, nil
	}
	d := newDraft(s.catalog)
	c := &checker{cat: s.catalog, assets: map[string]bool{}}
	settings := projectSettings{Title: &in.Title}
	if in.Language != "" {
		settings.Language = &in.Language
	}
	if in.Design != "" {
		settings.Design = &in.Design
	}
	if in.Preset != "" {
		settings.Preset = &in.Preset
	}
	if err := c.settings(d, settings); err != nil {
		return toolError(ctx, userError{err}), nil, nil
	}
	slides, err := c.newSlides(d, in.Slides)
	if err != nil {
		return toolError(ctx, userError{err}), nil, nil
	}
	if len(slides) > s.catalog.MaxSlides {
		return toolError(ctx, userError{fmt.Errorf("a wrapped can have at most %d slides", s.catalog.MaxSlides)}), nil, nil
	}
	d.setSlides(slides)
	id, token, err := s.createProject(ctx, d)
	if err != nil {
		return toolError(ctx, err), nil, nil
	}
	slog.InfoContext(ctx, "project created by an AI", slog.String("project_id", id))
	return nil, &createOutput{
		EditLink: s.editLink(id, token),
		Slides:   slideSummary(d),
		Next:     "Give the user the edit link now. They see your changes live there, and share the wrapped from there when it is done.",
	}, nil
}

func (c *checker) newSlides(d draft, inputs []slideInput) ([]map[string]any, error) {
	slides := d.slides()
	added := make([]map[string]any, 0, len(inputs))
	for i, in := range inputs {
		slide, err := c.slide(d, in, nil)
		if err != nil {
			return nil, fmt.Errorf("slide %d: %w", i+1, err)
		}
		// The next new slide has to know this id is taken.
		d.setSlides(append(slices.Clone(slides), append(added, slide)...))
		added = append(added, slide)
	}
	d.setSlides(slides)
	return append(slides, added...), nil
}

// slideSummary lists the slides with their ids, so the AI can refer to them.
func slideSummary(d draft) []slideRef {
	slides := d.slides()
	out := make([]slideRef, len(slides))
	for i, s := range slides {
		data, _ := s["data"].(map[string]any)
		out[i].ID, _ = s["id"].(string)
		out[i].Layout, _ = s["layout"].(string)
		out[i].Title, _ = data["title"].(string)
		out[i].Hidden, _ = s["hidden"].(bool)
	}
	return out
}

type linkInput struct {
	EditLink string `json:"edit_link" jsonschema:"the edit link of the wrapped, with the part after the #"`
}

func (s *Server) toolGet(ctx context.Context, _ *mcp.CallToolRequest, in linkInput) (*mcp.CallToolResult, *getOutput, error) {
	project, err := s.projectOf(ctx, in.EditLink)
	if err != nil {
		return toolError(ctx, userErrorIf(err)), nil, nil
	}
	row, err := s.Database.GetProject(ctx, project)
	if err != nil {
		return toolError(ctx, err), nil, nil
	}
	var wrapped any
	_ = json.Unmarshal(row.Draft, &wrapped)
	out := &getOutput{Version: row.Version, Wrapped: wrapped, ChangedAt: row.UpdatedAt.Time.Format(time.RFC3339)}
	if row.PublishedAt.Valid {
		out.ShareLink = s.Config.Backend.PublicURL + "/s/" + project
		out.PublishedAt = row.PublishedAt.Time.Format(time.RFC3339)
	}
	return nil, out, nil
}

// userErrorIf marks the errors of projectOf that are about the link.
func userErrorIf(err error) error {
	if strings.HasPrefix(err.Error(), "failed") {
		return err
	}
	return userError{err}
}

type addSlidesInput struct {
	EditLink string       `json:"edit_link" jsonschema:"the edit link of the wrapped"`
	Slides   []slideInput `json:"slides" jsonschema:"the new slides, in order"`
	After    string       `json:"after,omitempty" jsonschema:"the id of the slide they come after. Empty adds them at the end, start before the first"`
}

func (s *Server) toolAddSlides(ctx context.Context, _ *mcp.CallToolRequest, in addSlidesInput) (*mcp.CallToolResult, *changeOutput, error) {
	return s.change(ctx, in.EditLink, func(d draft, c *checker) error {
		old := d.slides()
		all, err := c.newSlides(d, in.Slides)
		if err != nil {
			return err
		}
		added := all[len(old):]
		at := len(old)
		if in.After == "start" {
			at = 0
		} else if in.After != "" {
			if at, err = d.slideIndex(in.After); err != nil {
				return err
			}
			at++
		}
		d.setSlides(slices.Insert(old, at, added...))
		return nil
	})
}

type updateSlideInput struct {
	EditLink string `json:"edit_link" jsonschema:"the edit link of the wrapped"`
	SlideID  string `json:"slide_id" jsonschema:"the id of the slide"`
	slideInput
}

func (s *Server) toolUpdateSlide(ctx context.Context, _ *mcp.CallToolRequest, in updateSlideInput) (*mcp.CallToolResult, *changeOutput, error) {
	return s.change(ctx, in.EditLink, func(d draft, c *checker) error {
		i, err := d.slideIndex(in.SlideID)
		if err != nil {
			return err
		}
		slides := d.slides()
		slide, err := c.slide(d, in.slideInput, clone(slides[i]))
		if err != nil {
			return err
		}
		slides[i] = slide
		d.setSlides(slides)
		return nil
	})
}

type moveSlidesInput struct {
	EditLink string   `json:"edit_link" jsonschema:"the edit link of the wrapped"`
	SlideIDs []string `json:"slide_ids" jsonschema:"the slides to move, in the order they should have"`
	After    string   `json:"after,omitempty" jsonschema:"the id of the slide they come after, or start for the beginning"`
}

func (s *Server) toolMoveSlides(ctx context.Context, _ *mcp.CallToolRequest, in moveSlidesInput) (*mcp.CallToolResult, *changeOutput, error) {
	return s.change(ctx, in.EditLink, func(d draft, _ *checker) error {
		if in.After == "" {
			return errors.New("after has to be the id of a slide, or start")
		}
		if slices.Contains(in.SlideIDs, in.After) {
			return errors.New("a slide can't come after itself")
		}
		var moving []map[string]any
		for _, id := range in.SlideIDs {
			i, err := d.slideIndex(id)
			if err != nil {
				return err
			}
			moving = append(moving, d.slides()[i])
		}
		rest := slices.DeleteFunc(d.slides(), func(s map[string]any) bool { return slices.Contains(in.SlideIDs, s["id"].(string)) })
		at := 0
		if in.After != "start" {
			d.setSlides(rest)
			i, err := d.slideIndex(in.After)
			if err != nil {
				return err
			}
			at = i + 1
		}
		d.setSlides(slices.Insert(rest, at, moving...))
		return nil
	})
}

type removeSlidesInput struct {
	EditLink string   `json:"edit_link" jsonschema:"the edit link of the wrapped"`
	SlideIDs []string `json:"slide_ids" jsonschema:"the slides to remove"`
}

func (s *Server) toolRemoveSlides(ctx context.Context, _ *mcp.CallToolRequest, in removeSlidesInput) (*mcp.CallToolResult, *changeOutput, error) {
	return s.change(ctx, in.EditLink, func(d draft, _ *checker) error {
		for _, id := range in.SlideIDs {
			if _, err := d.slideIndex(id); err != nil {
				return err
			}
		}
		d.setSlides(slices.DeleteFunc(d.slides(), func(s map[string]any) bool { return slices.Contains(in.SlideIDs, s["id"].(string)) }))
		return nil
	})
}

type updateWrappedInput struct {
	EditLink string `json:"edit_link" jsonschema:"the edit link of the wrapped"`
	projectSettings
}

func (s *Server) toolUpdateWrapped(ctx context.Context, _ *mcp.CallToolRequest, in updateWrappedInput) (*mcp.CallToolResult, *changeOutput, error) {
	return s.change(ctx, in.EditLink, func(d draft, c *checker) error {
		return c.settings(d, in.projectSettings)
	})
}

// change applies a change to the project of an edit link and answers with its slides.
func (s *Server) change(ctx context.Context, link string, change func(d draft, c *checker) error) (*mcp.CallToolResult, *changeOutput, error) {
	project, err := s.projectOf(ctx, link)
	if err != nil {
		return toolError(ctx, userErrorIf(err)), nil, nil
	}
	var slides []slideRef
	version, err := s.changeProject(ctx, project, func(d draft, c *checker) error {
		if err := change(d, c); err != nil {
			return userError{err}
		}
		slides = slideSummary(d)
		return nil
	})
	if err != nil {
		return toolError(ctx, err), nil, nil
	}
	return nil, &changeOutput{Version: version, Slides: slides}, nil
}

type fileURLInput struct {
	EditLink string `json:"edit_link" jsonschema:"the edit link of the wrapped"`
	URL      string `json:"url" jsonschema:"an https address of a picture or song file"`
}

func (s *Server) toolAddFileFromURL(ctx context.Context, req *mcp.CallToolRequest, in fileURLInput) (*mcp.CallToolResult, *fileOutput, error) {
	project, err := s.projectOf(ctx, in.EditLink)
	if err != nil {
		return toolError(ctx, userErrorIf(err)), nil, nil
	}
	if !s.mcpUploads.allow(mcpClientAddr(ctx)) {
		return toolError(ctx, userError{errors.New("a lot of files were added from here, please try again later")}), nil, nil
	}
	id, err := s.fetchAsset(ctx, project, in.URL)
	if err != nil {
		return toolError(ctx, err), nil, nil
	}
	return nil, fileAnswer(id), nil
}

func fileAnswer(id string) *fileOutput {
	if strings.HasPrefix(id, "song-") {
		return &fileOutput{ID: id, Kind: "song", Use: "Use it with update_wrapped: music {source: song, song: <id>}."}
	}
	return &fileOutput{ID: id, Kind: "picture", Use: "Use the id in the picture fields of slides."}
}

func (s *Server) toolUploadLink(ctx context.Context, _ *mcp.CallToolRequest, in linkInput) (*mcp.CallToolResult, *uploadLinkOutput, error) {
	project, err := s.projectOf(ctx, in.EditLink)
	if err != nil {
		return toolError(ctx, userErrorIf(err)), nil, nil
	}
	code, expires := s.uploadLinks.create(project, 0, time.Now())
	link := s.Config.Backend.PublicURL + "/api/uploads/" + code
	return nil, &uploadLinkOutput{
		UploadURL: link,
		ExpiresAt: expires.Format(time.RFC3339),
		How:       fmt.Sprintf("curl -T <file> %s  (one file, PUT or POST with the bytes as body). The answer has the id of the file.", link),
	}, nil
}

type clientAddrKey struct{}

// withClientAddr remembers where a request comes from, since MCP tools only get its context.
func (s *Server) withClientAddr(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientAddrKey{}, s.clientAddr(r))))
	})
}

// mcpClientAddr is the address an MCP request comes from, for the limits.
func mcpClientAddr(ctx context.Context) netip.Addr {
	addr, ok := ctx.Value(clientAddrKey{}).(netip.Addr)
	if !ok {
		return netip.IPv4Unspecified()
	}
	return addr
}
