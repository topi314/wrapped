package backend

import (
	"fmt"
	"slices"
	"strings"
)

// guide describes for AIs what a wrapped can have. topic is layouts, looks, or empty for both.
func (s *Server) guide(topic string) string {
	var b strings.Builder
	c := s.catalog
	if topic == "" || topic == "layouts" {
		b.WriteString(`# Slides

A slide has a layout and data with the fields of the layout. Text fields take plain text, numbers can be written as you like ("1,234", "12k"). Fields that are left out stay empty. Picture fields take ids from add_file_from_url, upload_file or get_upload_link. A slide can also have seconds, transition, hidden, and photo (a picture above the content, only for `)
		b.WriteString(strings.Join(c.HeaderPhoto, ", "))
		b.WriteString(").\n\nTips: start with a cover and end with a summary or text slide. Spotlight takes two slides and builds up suspense. Keep texts short, they are shown large on a phone screen.\n\n")
		for _, l := range c.Layouts {
			fmt.Fprintf(&b, "## %s — %s\n%s\n", l.Key, l.Label, l.Help)
			for _, f := range l.Fields {
				fmt.Fprintf(&b, "- %s (%s", f.Key, fieldType(f))
				if f.Max > 0 && f.Type != "range" {
					fmt.Fprintf(&b, ", at most %g", f.Max)
				}
				fmt.Fprintf(&b, "): %s", f.Label)
				if f.Hint != "" {
					fmt.Fprintf(&b, ". %s", f.Hint)
				}
				if d, ok := l.Defaults[f.Key]; ok {
					fmt.Fprintf(&b, ". Default: %v", d)
				}
				b.WriteString("\n")
				for _, col := range f.Columns {
					fmt.Fprintf(&b, "  - %s (%s", col.Key, col.Type)
					if col.Max > 0 {
						fmt.Fprintf(&b, ", at most %d", col.Max)
					}
					fmt.Fprintf(&b, "): %s\n", col.Label)
				}
			}
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, `## Blocks of the free canvas
Each block: {type: %s, x, y (the middle, 0 to 1 of the content area), w, h (size, 0 to 1), rotate (degrees), opacity (0.1 to 1), enter (%s), delay (seconds)}.
- text: text, size (24 to 400), align (left, center, right), color, surface (a background color, optional)
- emoji: text with one emoji
- shape: shape (%s), color
- image: image (a picture id), round (true or false)
Colors are theme colors (%s) or hex like #ff8800. Theme colors change with the design.

`, strings.Join(c.Blocks.Types, ", "), strings.Join(sortedKeys(c.Blocks.Enters), ", "), strings.Join(sortedKeys(c.Blocks.Shapes), ", "), strings.Join(sortedKeys(c.ColorKeys), ", "))
	}
	if topic == "" || topic == "looks" {
		b.WriteString("# Designs\nEach design has color presets, the first is the default. Some bring their own transition.\n")
		for _, d := range c.Designs {
			presets := make([]string, len(d.Presets))
			for i, p := range d.Presets {
				presets[i] = fmt.Sprintf("%s (%s)", p.Key, p.Label)
			}
			fmt.Fprintf(&b, "- %s — %s. Presets: %s", d.Key, d.Label, strings.Join(presets, ", "))
			if len(d.Toggles) > 0 {
				fmt.Fprintf(&b, ". Toggles: %s", strings.Join(d.Toggles, ", "))
			}
			if d.FixedFont {
				b.WriteString(". Always its own font")
			}
			b.WriteString("\n")
		}
		b.WriteString("\n# Transitions\nFor the whole wrapped or one slide. The mixes change from slide to slide and only work for the whole wrapped.\n")
		for _, t := range c.Transitions {
			keys := sortedKeys(t.Choices)
			parts := make([]string, len(keys))
			for i, k := range keys {
				parts[i] = fmt.Sprintf("%s (%s)", k, t.Choices[k])
			}
			fmt.Fprintf(&b, "- %s: %s\n", t.Group, strings.Join(parts, ", "))
		}
		fonts := make([]string, 0, len(c.Fonts))
		for _, k := range sortedKeys(c.Fonts) {
			fonts = append(fonts, fmt.Sprintf("%s (%s)", k, c.Fonts[k]))
		}
		fmt.Fprintf(&b, "\n# Fonts\n%s\n", strings.Join(fonts, ", "))
		colors := make([]string, 0, len(c.ColorKeys))
		for _, k := range sortedKeys(c.ColorKeys) {
			colors = append(colors, fmt.Sprintf("%s (%s)", k, c.ColorKeys[k]))
		}
		fmt.Fprintf(&b, "\n# Colors\nKeys for own colors: %s\n", strings.Join(colors, ", "))
		tracks := make([]string, 0, len(c.Tracks))
		for _, k := range sortedKeys(c.Tracks) {
			tracks = append(tracks, fmt.Sprintf("%s (%s)", k, c.Tracks[k]))
		}
		fmt.Fprintf(&b, "\n# Music\nBuilt-in tracks: %s. Or an uploaded song.\n", strings.Join(tracks, ", "))
		languages := make([]string, 0, len(c.Languages))
		for _, k := range sortedKeys(c.Languages) {
			languages = append(languages, k+" ("+c.Languages[k]+")")
		}
		slices.Sort(languages)
		fmt.Fprintf(&b, "\n# Languages\nFor the texts the designs write themselves: %s\n", strings.Join(languages, ", "))
	}
	if b.Len() == 0 {
		return "The topic has to be layouts, looks, or empty for everything."
	}
	return b.String()
}

func fieldType(f catalogField) string {
	switch f.Type {
	case "select":
		return "one of " + strings.Join(sortedKeys(f.Options), ", ")
	case "toggle":
		return "true or false"
	case "range":
		return fmt.Sprintf("number from %g to %g", f.Min, f.Max)
	case "image":
		return "picture id"
	case "images":
		return "list of picture ids"
	case "rows":
		return "list of rows"
	case "blocks":
		return "list of blocks, see below"
	case "textarea":
		return "longer text"
	default:
		return "text"
	}
}
