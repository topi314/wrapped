package backend

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// catalog.json describes the layouts, designs and transitions of the engine. It is made from the JavaScript by
// frontend/scripts/catalog.mjs, so the engine stays the one place where they are defined.
//
//go:embed catalog.json
var catalogJSON []byte

type catalogColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Max   int    `json:"max,omitempty"`
}

type catalogField struct {
	Key         string            `json:"key"`
	Type        string            `json:"type"`
	Label       string            `json:"label"`
	Max         float64           `json:"max,omitempty"`
	Min         float64           `json:"min,omitempty"`
	Step        float64           `json:"step,omitempty"`
	Hint        string            `json:"hint,omitempty"`
	Placeholder string            `json:"placeholder,omitempty"`
	Options     map[string]string `json:"options,omitempty"`
	Columns     []catalogColumn   `json:"columns,omitempty"`
}

type catalogLayout struct {
	Key      string         `json:"key"`
	Label    string         `json:"label"`
	Help     string         `json:"help"`
	Fields   []catalogField `json:"fields"`
	Defaults map[string]any `json:"defaults"`
}

func (l *catalogLayout) field(key string) *catalogField {
	for i := range l.Fields {
		if l.Fields[i].Key == key {
			return &l.Fields[i]
		}
	}
	return nil
}

type catalogPreset struct {
	Key   string         `json:"key"`
	Label string         `json:"label"`
	Theme map[string]any `json:"theme"`
}

type catalogDesign struct {
	Key       string          `json:"key"`
	Label     string          `json:"label"`
	FixedFont bool            `json:"fixedFont"`
	Toggles   []string        `json:"toggles"`
	Elements  bool            `json:"elements"`
	Presets   []catalogPreset `json:"presets"`
}

func (d *catalogDesign) preset(key string) *catalogPreset {
	for i := range d.Presets {
		if d.Presets[i].Key == key {
			return &d.Presets[i]
		}
	}
	return nil
}

type catalogTransitions struct {
	Group   string            `json:"group"`
	Choices map[string]string `json:"choices"`
}

type Catalog struct {
	MaxSlides     int                  `json:"maxSlides"`
	HeaderPhoto   []string             `json:"headerPhoto"`
	Layouts       []catalogLayout      `json:"layouts"`
	DefaultDesign string               `json:"defaultDesign"`
	Designs       []catalogDesign      `json:"designs"`
	Fonts         map[string]string    `json:"fonts"`
	ColorKeys     map[string]string    `json:"colorKeys"`
	ToggleKeys    map[string]string    `json:"toggleKeys"`
	Transitions   []catalogTransitions `json:"transitions"`
	Tracks        map[string]string    `json:"tracks"`
	StandardTrack string               `json:"standardTrack"`
	Languages     map[string]string    `json:"languages"`
	Blocks        struct {
		Types  []string          `json:"types"`
		Shapes map[string]string `json:"shapes"`
		Enters map[string]string `json:"enters"`
	} `json:"blocks"`
}

func loadCatalog() (*Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		return nil, fmt.Errorf("failed to read catalog.json: %w", err)
	}
	if len(c.Layouts) == 0 || c.design(c.DefaultDesign) == nil || c.Tracks[c.StandardTrack] == "" {
		return nil, fmt.Errorf("catalog.json is incomplete, run npm run catalog")
	}
	return &c, nil
}

func (c *Catalog) layout(key string) *catalogLayout {
	for i := range c.Layouts {
		if c.Layouts[i].Key == key {
			return &c.Layouts[i]
		}
	}
	return nil
}

func (c *Catalog) design(key string) *catalogDesign {
	for i := range c.Designs {
		if c.Designs[i].Key == key {
			return &c.Designs[i]
		}
	}
	return nil
}

func (c *Catalog) hasTransition(key string) bool {
	for _, group := range c.Transitions {
		if _, ok := group.Choices[key]; ok {
			return true
		}
	}
	return false
}

func (c *Catalog) layoutKeys() []string {
	keys := make([]string, len(c.Layouts))
	for i, l := range c.Layouts {
		keys[i] = l.Key
	}
	return keys
}

func (c *Catalog) designKeys() []string {
	keys := make([]string, len(c.Designs))
	for i, d := range c.Designs {
		keys[i] = d.Key
	}
	return keys
}

// sortedKeys returns the keys of a map in a fixed order, for messages.
func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}
