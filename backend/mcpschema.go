package backend

import (
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The answers of the tools. Their schemas go out as outputSchema, and the SDK sends them as structuredContent.

type slideRef struct {
	ID     string `json:"id" jsonschema:"the id of the slide, for the other tools"`
	Layout string `json:"layout"`
	Title  string `json:"title" jsonschema:"the title field of the slide, if it has one"`
	Hidden bool   `json:"hidden,omitempty"`
}

type createOutput struct {
	EditLink string     `json:"edit_link" jsonschema:"the secret link to the editor. Give it only to the user"`
	Slides   []slideRef `json:"slides"`
	Next     string     `json:"next" jsonschema:"what to do next"`
}

type getOutput struct {
	Version     int64  `json:"version"`
	Wrapped     any    `json:"wrapped" jsonschema:"the whole wrapped, as the editor keeps it"`
	ChangedAt   string `json:"changed_at"`
	ShareLink   string `json:"share_link,omitempty" jsonschema:"the public link, once the user shared the wrapped"`
	PublishedAt string `json:"published_at,omitempty"`
}

type changeOutput struct {
	Version int64      `json:"version"`
	Slides  []slideRef `json:"slides" jsonschema:"all slides after the change, in order"`
}

type fileOutput struct {
	ID   string `json:"id" jsonschema:"the id to use in slides or the music"`
	Kind string `json:"kind" jsonschema:"picture or song"`
	Use  string `json:"use" jsonschema:"where the id goes"`
}

type uploadLinkOutput struct {
	UploadURL string `json:"upload_url"`
	ExpiresAt string `json:"expires_at"`
	How       string `json:"how"`
}

// inputSchema is the schema of a tool's arguments, with the choices of the catalog and the limits of the checks, so
// apps can check arguments before calling.
func inputSchema[T any](c *Catalog) *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	if p := s.Properties; p != nil {
		if p["topic"] != nil {
			setEnum(p["topic"], "", "layouts", "looks")
		}
		if p["slides"] != nil && p["slides"].Items != nil {
			slideSchema(p["slides"].Items, c)
		}
		if p["slide_id"] != nil {
			slideSchema(s, c)
		}
		if p["music"] != nil || p["transition_speed"] != nil {
			settingsSchema(s, c)
		}
		if p["design"] != nil {
			setEnum(p["design"], c.designKeys()...)
		}
		if p["language"] != nil {
			setEnum(p["language"], sortedKeys(c.Languages)...)
		}
	}
	return s
}

func slideSchema(s *jsonschema.Schema, c *Catalog) {
	p := s.Properties
	layouts := make([]string, len(c.Layouts))
	for i, l := range c.Layouts {
		layouts[i] = l.Key
	}
	setEnum(p["layout"], layouts...)
	setRange(p["seconds"], 0, maxSlideSeconds)
	mixes := strings.Split(ownTransitionMix, ",")
	transitions := []string{""}
	for _, t := range transitionKeys(c) {
		if !slices.Contains(mixes, t) {
			transitions = append(transitions, t)
		}
	}
	setEnum(p["transition"], transitions...)
}

func settingsSchema(s *jsonschema.Schema, c *Catalog) {
	p := s.Properties
	setRange(p["seconds"], minSeconds, maxSeconds)
	setRange(p["transition_speed"], 0.5, 2)
	setEnum(p["font"], sortedKeys(c.Fonts)...)
	setEnum(p["transition"], transitionKeys(c)...)
	setEnum(p["pictures"], "design", "square")
	setEnum(p["cover_picture"], "design", "square", "whole")
	if p["colors"] != nil {
		p["colors"].PropertyNames = enumSchema(sortedKeys(c.ColorKeys))
		if v := p["colors"].AdditionalProperties; v != nil {
			v.Pattern = hexColor.String()
		}
	}
	if p["toggles"] != nil {
		p["toggles"].PropertyNames = enumSchema(sortedKeys(c.ToggleKeys))
	}
	if m := p["music"]; m != nil {
		setEnum(m.Properties["source"], "track", "song", "none")
		// No enum for track: the check also takes the name of a track, in any case.
		setRange(m.Properties["start"], 0, -1)
	}
}

func transitionKeys(c *Catalog) []string {
	var keys []string
	for _, group := range c.Transitions {
		keys = append(keys, sortedKeys(group.Choices)...)
	}
	return keys
}

func enumSchema(values []string) *jsonschema.Schema {
	s := &jsonschema.Schema{Type: "string"}
	setEnum(s, values...)
	return s
}

// setEnum limits a string to values. A field that may be null, for "stays as it is", still may be.
func setEnum(s *jsonschema.Schema, values ...string) {
	if s == nil {
		return
	}
	s.Enum = make([]any, 0, len(values)+1)
	for _, v := range values {
		s.Enum = append(s.Enum, v)
	}
	if slices.Contains(s.Types, "null") {
		s.Enum = append(s.Enum, nil)
	}
}

// setRange limits a number. A negative maximum means none.
func setRange(s *jsonschema.Schema, minimum, maximum float64) {
	if s == nil {
		return
	}
	s.Minimum = &minimum
	if maximum >= 0 {
		s.Maximum = &maximum
	}
}

// structured answers a tool that has no typed handler, like the SDK does for the others.
func structured(v any) *mcp.CallToolResult {
	r := toolResult(v)
	r.StructuredContent = v
	return r
}

func outputSchema[T any]() *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	return s
}
