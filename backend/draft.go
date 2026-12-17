package backend

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A draft is a project as the website saves it, see normalizeProject in frontend/app/engine/store.js. It stays a plain
// map, so that whatever this file doesn't know about is kept as it is.
type draft map[string]any

// slideInput is a slide as AIs send it. Fields that are nil stay as they are.
type slideInput struct {
	Layout     string         `json:"layout,omitempty" jsonschema:"one of the layouts in the guide"`
	Data       map[string]any `json:"data,omitempty" jsonschema:"the fields of the layout, see the guide. Fields that are left out are empty, and on an existing slide they stay as they are"`
	Seconds    *float64       `json:"seconds,omitempty" jsonschema:"how long the slide is shown, 2 to 30. 0 uses the seconds of the whole wrapped"`
	Transition *string        `json:"transition,omitempty" jsonschema:"the transition into this slide, see the guide. Empty uses the one of the whole wrapped"`
	Photo      *string        `json:"photo,omitempty" jsonschema:"a picture id shown above the content, for the layouts the guide names. Empty removes it"`
	Hidden     *bool          `json:"hidden,omitempty" jsonschema:"hidden slides stay in the editor but aren't shown"`
}

const (
	maxText          = 5000
	maxBlockText     = 500
	maxTitleText     = 120
	minSlideSeconds  = 2
	maxSlideSeconds  = 30
	minSeconds       = 3
	maxSeconds       = 15
	ownTransitionMix = "mix,cursed,surprise"
)

var (
	hexColor = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	// blockStarts are the sizes and colors new blocks get in the editor, see BlocksField.vue.
	blockStarts = map[string]map[string]any{
		"text":  {"text": "", "w": 0.8, "h": 0.15, "size": 90.0, "color": "text", "align": "center"},
		"image": {"w": 0.6, "h": 0.35},
		"emoji": {"text": "✨", "w": 0.3, "h": 0.18},
		"shape": {"shape": "circle", "w": 0.4, "h": 0.23, "color": "blobA"},
	}
)

// newDraft returns a project like the website's defaultProject.
func newDraft(cat *Catalog) draft {
	design := cat.design(cat.DefaultDesign)
	return draft{
		"version":         1.0,
		"title":           "",
		"language":        "en",
		"seconds":         5.0,
		"transitionSpeed": 1.0,
		"seed":            float64(newSeed()),
		"theme":           clone(design.Presets[0].Theme),
		"music":           map[string]any{"source": "track", "track": cat.StandardTrack, "asset": nil, "name": "", "start": 0.0},
		"slides":          []any{},
	}
}

// newSeed returns a seed for the order of the transition mixes, like newSeed in transitions.js.
func newSeed() int64 {
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	return 1 + int64(binary.BigEndian.Uint32(buf)%2147483646)
}

func parseStoredDraft(raw []byte) (draft, error) {
	var d draft
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	if _, ok := d["slides"].([]any); !ok {
		d["slides"] = []any{}
	}
	if _, ok := d["theme"].(map[string]any); !ok {
		d["theme"] = map[string]any{}
	}
	if _, ok := d["music"].(map[string]any); !ok {
		d["music"] = map[string]any{}
	}
	return d, nil
}

func (d draft) slides() []map[string]any {
	var slides []map[string]any
	for _, s := range d["slides"].([]any) {
		if slide, ok := s.(map[string]any); ok {
			slides = append(slides, slide)
		}
	}
	return slides
}

func (d draft) setSlides(slides []map[string]any) {
	list := make([]any, len(slides))
	for i, s := range slides {
		list[i] = s
	}
	d["slides"] = list
}

func (d draft) theme() map[string]any { return d["theme"].(map[string]any) }
func (d draft) music() map[string]any { return d["music"].(map[string]any) }

// slideIndex returns where a slide is, or an error that lists the slides there are.
func (d draft) slideIndex(id string) (int, error) {
	slides := d.slides()
	for i, s := range slides {
		if s["id"] == id {
			return i, nil
		}
	}
	ids := make([]string, len(slides))
	for i, s := range slides {
		ids[i], _ = s["id"].(string)
	}
	return -1, fmt.Errorf("there is no slide %q. The slides are: %s", id, strings.Join(ids, ", "))
}

func (d draft) newSlideID() string {
	for {
		buf := make([]byte, 4)
		_, _ = rand.Read(buf)
		id := hex.EncodeToString(buf)
		if _, err := d.slideIndex(id); err != nil {
			return id
		}
	}
}

// checker checks what AIs send against the catalog. assets are the pictures and songs of the project.
type checker struct {
	cat    *Catalog
	assets map[string]bool
}

// slide turns an input into a slide, or changes an existing one when slide isn't nil.
func (c *checker) slide(d draft, in slideInput, slide map[string]any) (map[string]any, error) {
	if slide == nil {
		if in.Layout == "" {
			return nil, fmt.Errorf("a new slide needs a layout, one of: %s", strings.Join(c.cat.layoutKeys(), ", "))
		}
		slide = map[string]any{"id": d.newSlideID(), "hidden": false, "seconds": nil, "transition": "", "photo": nil}
	}
	key, _ := slide["layout"].(string)
	var base map[string]any
	if in.Layout != "" && in.Layout != key {
		// Fields that both layouts have are kept, like the title.
		key = in.Layout
		base, _ = slide["data"].(map[string]any)
		slide["data"] = nil
	}
	layout := c.cat.layout(key)
	if layout == nil {
		return nil, fmt.Errorf("there is no layout %q, use one of: %s", key, strings.Join(c.cat.layoutKeys(), ", "))
	}
	slide["layout"] = key

	data, _ := slide["data"].(map[string]any)
	if data == nil {
		data = c.emptyData(layout)
		for k, v := range base {
			if f := layout.field(k); f != nil {
				if value, err := c.value(f, v); err == nil {
					data[k] = value
				}
			}
		}
	}
	for k, v := range in.Data {
		f := layout.field(k)
		if f == nil {
			names := make([]string, len(layout.Fields))
			for i, f := range layout.Fields {
				names[i] = f.Key
			}
			return nil, fmt.Errorf("the layout %q has no field %q, its fields are: %s", key, k, strings.Join(names, ", "))
		}
		value, err := c.value(f, v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		data[k] = value
	}
	slide["data"] = data

	if in.Seconds != nil {
		switch s := *in.Seconds; {
		case s == 0:
			slide["seconds"] = nil
		case s < minSlideSeconds || s > maxSlideSeconds:
			return nil, fmt.Errorf("seconds has to be between %d and %d, or 0 for the seconds of the whole wrapped", minSlideSeconds, maxSlideSeconds)
		default:
			slide["seconds"] = s
		}
	}
	if in.Transition != nil {
		if t := *in.Transition; t != "" && (!c.cat.hasTransition(t) || slices.Contains(strings.Split(ownTransitionMix, ","), t)) {
			return nil, fmt.Errorf("%q isn't a transition a slide can have, see the guide. Mixes only work for the whole wrapped", t)
		}
		slide["transition"] = *in.Transition
	}
	if in.Photo != nil {
		if *in.Photo != "" && !slices.Contains(c.cat.HeaderPhoto, key) {
			return nil, fmt.Errorf("the layout %q can't have a picture above its content, only %s can", key, strings.Join(c.cat.HeaderPhoto, ", "))
		}
		photo, err := c.picture(*in.Photo)
		if err != nil {
			return nil, fmt.Errorf("photo: %w", err)
		}
		slide["photo"] = photo
	}
	if !slices.Contains(c.cat.HeaderPhoto, key) {
		slide["photo"] = nil
	}
	if in.Hidden != nil {
		slide["hidden"] = *in.Hidden
	}
	return slide, nil
}

// emptyData returns the fields of a layout without content. Settings like the look of a list keep their defaults.
func (c *checker) emptyData(layout *catalogLayout) map[string]any {
	data := make(map[string]any, len(layout.Fields))
	for _, f := range layout.Fields {
		switch f.Type {
		case "toggle", "select", "range":
			data[f.Key] = layout.Defaults[f.Key]
		case "image":
			data[f.Key] = nil
		case "images", "rows", "blocks":
			data[f.Key] = []any{}
		default:
			data[f.Key] = ""
		}
	}
	return data
}

func (c *checker) value(f *catalogField, v any) (any, error) {
	switch f.Type {
	case "toggle":
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New("has to be true or false")
		}
		return b, nil
	case "select":
		s, _ := v.(string)
		if _, ok := f.Options[s]; !ok {
			return nil, fmt.Errorf("has to be one of: %s", strings.Join(sortedKeys(f.Options), ", "))
		}
		return s, nil
	case "range":
		n, ok := v.(float64)
		if !ok || n < f.Min || n > f.Max {
			return nil, fmt.Errorf("has to be a number from %g to %g", f.Min, f.Max)
		}
		return n, nil
	case "image":
		s, _ := v.(string)
		return c.picture(s)
	case "images":
		list, ok := v.([]any)
		if !ok || len(list) > int(f.Max) {
			return nil, fmt.Errorf("has to be a list of at most %g picture ids", f.Max)
		}
		out := make([]any, 0, len(list))
		for _, item := range list {
			s, _ := item.(string)
			p, err := c.picture(s)
			if err != nil || p == nil {
				return nil, fmt.Errorf("%q isn't a picture of this wrapped", s)
			}
			out = append(out, p)
		}
		return out, nil
	case "rows":
		return c.rows(f, v)
	case "blocks":
		return c.blocks(f, v)
	default:
		return text(v, int(f.Max))
	}
}

func (c *checker) rows(f *catalogField, v any) (any, error) {
	list, ok := v.([]any)
	if !ok || len(list) > int(f.Max) {
		return nil, fmt.Errorf("has to be a list of at most %g rows", f.Max)
	}
	out := make([]any, 0, len(list))
	for i, item := range list {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("row %d has to be an object", i+1)
		}
		clean := make(map[string]any, len(f.Columns))
		for _, col := range f.Columns {
			value := row[col.Key]
			var err error
			if col.Type == "image" {
				s, _ := value.(string)
				clean[col.Key], err = c.picture(s)
			} else {
				clean[col.Key], err = text(value, col.Max)
			}
			if err != nil {
				return nil, fmt.Errorf("row %d, %s: %w", i+1, col.Key, err)
			}
		}
		for key := range row {
			if _, ok := clean[key]; !ok {
				names := make([]string, len(f.Columns))
				for j, col := range f.Columns {
					names[j] = col.Key
				}
				return nil, fmt.Errorf("row %d has %q, but the columns are: %s", i+1, key, strings.Join(names, ", "))
			}
		}
		out = append(out, clean)
	}
	return out, nil
}

// blocks checks the free canvas. Positions and sizes are shares of the content area: x and y are the middle.
func (c *checker) blocks(f *catalogField, v any) (any, error) {
	list, ok := v.([]any)
	if !ok || len(list) > int(f.Max) {
		return nil, fmt.Errorf("has to be a list of at most %g blocks", f.Max)
	}
	out := make([]any, 0, len(list))
	ids := map[string]bool{}
	for i, item := range list {
		block, err := c.block(item, ids)
		if err != nil {
			return nil, fmt.Errorf("block %d: %w", i+1, err)
		}
		out = append(out, block)
	}
	return out, nil
}

func (c *checker) block(item any, ids map[string]bool) (map[string]any, error) {
	in, ok := item.(map[string]any)
	if !ok {
		return nil, errors.New("has to be an object")
	}
	kind, _ := in["type"].(string)
	start, ok := blockStarts[kind]
	if !ok {
		return nil, fmt.Errorf("type has to be one of: %s", strings.Join(c.cat.Blocks.Types, ", "))
	}
	b := map[string]any{"type": kind, "x": 0.5, "y": 0.5, "rotate": 0.0, "opacity": 1.0, "enter": "design", "delay": 0.0}
	for k, v := range start {
		b[k] = v
	}
	id, _ := in["id"].(string)
	if id == "" || len(id) > 40 || ids[id] {
		buf := make([]byte, 4)
		_, _ = rand.Read(buf)
		id = hex.EncodeToString(buf)
	}
	ids[id] = true
	b["id"] = id

	number := func(key string, low, high float64) error {
		v, ok := in[key]
		if !ok {
			return nil
		}
		n, ok := v.(float64)
		if !ok || n < low || n > high || math.IsNaN(n) {
			return fmt.Errorf("%s has to be a number from %g to %g", key, low, high)
		}
		b[key] = n
		return nil
	}
	choice := func(key string, options map[string]string) error {
		v, ok := in[key]
		if !ok {
			return nil
		}
		s, _ := v.(string)
		if _, ok := options[s]; !ok {
			return fmt.Errorf("%s has to be one of: %s", key, strings.Join(sortedKeys(options), ", "))
		}
		b[key] = s
		return nil
	}
	color := func(key string, optional bool) error {
		v, ok := in[key]
		if !ok {
			return nil
		}
		s, _ := v.(string)
		if (s == "" || v == nil) && optional {
			delete(b, key)
			return nil
		}
		if _, ok := c.cat.ColorKeys[s]; !ok && !hexColor.MatchString(s) {
			return fmt.Errorf("%s has to be a color of the theme (%s) or a hex color like #ff8800", key, strings.Join(sortedKeys(c.cat.ColorKeys), ", "))
		}
		b[key] = s
		return nil
	}
	checks := []error{
		number("x", -1, 2), number("y", -1, 2), number("w", 0.02, 2), number("h", 0.01, 2),
		number("rotate", -180, 180), number("opacity", 0.1, 1), number("delay", 0, 20),
		choice("enter", c.cat.Blocks.Enters),
	}
	allowed := []string{"id", "type", "x", "y", "w", "h", "rotate", "opacity", "enter", "delay"}
	switch kind {
	case "text":
		checks = append(checks, number("size", 24, 400), choice("align", map[string]string{"left": "", "center": "", "right": ""}), color("color", false), color("surface", true))
		allowed = append(allowed, "text", "size", "align", "color", "surface")
	case "emoji":
		allowed = append(allowed, "text")
	case "shape":
		checks = append(checks, choice("shape", c.cat.Blocks.Shapes), color("color", false))
		allowed = append(allowed, "shape", "color")
	case "image":
		allowed = append(allowed, "image", "round")
		s, _ := in["image"].(string)
		picture, err := c.picture(s)
		if picture == nil && err == nil {
			err = errors.New("needs a picture id")
		}
		checks = append(checks, err)
		b["image"] = picture
		if round, ok := in["round"]; ok {
			r, ok := round.(bool)
			if !ok {
				checks = append(checks, errors.New("round has to be true or false"))
			}
			b["round"] = r
		}
	}
	if kind == "text" || kind == "emoji" {
		if v, ok := in["text"]; ok {
			s, err := text(v, maxBlockText)
			checks = append(checks, err)
			b["text"] = s
		}
	}
	if err := errors.Join(checks...); err != nil {
		return nil, err
	}
	for key := range in {
		if !slices.Contains(allowed, key) {
			return nil, fmt.Errorf("a %s block has no %q, it can have: %s", kind, key, strings.Join(allowed, ", "))
		}
	}
	return b, nil
}

// picture checks that a picture belongs to the project. An empty one is none.
func (c *checker) picture(id string) (any, error) {
	if id == "" {
		return nil, nil
	}
	if !strings.HasPrefix(id, "photo-") || !c.assets[id] {
		return nil, fmt.Errorf("%q isn't a picture of this wrapped. Add pictures with add_file_from_url, upload_file or get_upload_link first, and use the id you get", id)
	}
	return id, nil
}

func text(v any, limit int) (string, error) {
	var s string
	switch v := v.(type) {
	case nil:
	case string:
		s = v
	case float64:
		s = fmt.Sprint(v)
	case bool:
		s = fmt.Sprint(v)
	default:
		return "", errors.New("has to be text")
	}
	if limit <= 0 {
		limit = maxText
	}
	if n := utf8.RuneCountInString(s); n > limit {
		return "", fmt.Errorf("is %d characters long, it can have at most %d", n, limit)
	}
	if strings.ContainsRune(s, 0) {
		return "", errors.New("has a character that can't be saved")
	}
	return s, nil
}

func clone[T any](v T) T {
	data, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(data, &out)
	return out
}
