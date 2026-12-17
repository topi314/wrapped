package backend

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// projectSettings is everything about a wrapped that isn't a slide. Fields that are nil stay as they are.
type projectSettings struct {
	Title           *string           `json:"title,omitempty" jsonschema:"the name of the wrapped, for its link preview and the editor"`
	Language        *string           `json:"language,omitempty" jsonschema:"language of the texts the designs write themselves, a code from the guide. Your own texts stay as they are"`
	Seconds         *float64          `json:"seconds,omitempty" jsonschema:"seconds per slide, 3 to 15"`
	TransitionSpeed *float64          `json:"transition_speed,omitempty" jsonschema:"how fast transitions are, 0.5 to 2"`
	Design          *string           `json:"design,omitempty" jsonschema:"a design from the guide. It brings its own colors, font and often its own transition"`
	Preset          *string           `json:"preset,omitempty" jsonschema:"a color preset of the design"`
	Font            *string           `json:"font,omitempty" jsonschema:"a font from the guide"`
	Colors          map[string]string `json:"colors,omitempty" jsonschema:"own colors as hex, for keys from the guide like background or highlight"`
	Toggles         map[string]bool   `json:"toggles,omitempty" jsonschema:"effects the design has, like grain"`
	Transition      *string           `json:"transition,omitempty" jsonschema:"the transition between slides, see the guide"`
	ShuffleMix      bool              `json:"shuffle_transitions,omitempty" jsonschema:"true gives a transition mix a new random order"`
	Pictures        *string           `json:"pictures,omitempty" jsonschema:"shape of round pictures: design or square"`
	CoverPicture    *string           `json:"cover_picture,omitempty" jsonschema:"shape of the pictures on covers: design, square or whole"`
	Music           *musicInput       `json:"music,omitempty"`
}

type musicInput struct {
	Source string   `json:"source" jsonschema:"track for built-in music, song for an uploaded song, none for silence"`
	Track  string   `json:"track,omitempty" jsonschema:"a built-in track from the guide"`
	Song   string   `json:"song,omitempty" jsonschema:"the id of an uploaded song"`
	Name   string   `json:"name,omitempty" jsonschema:"what the song is called"`
	Start  *float64 `json:"start,omitempty" jsonschema:"where in the song it starts, in seconds"`
}

func (c *checker) settings(d draft, in projectSettings) error {
	var errs []error
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		if utf8.RuneCountInString(title) > maxTitleText || strings.ContainsRune(title, 0) {
			errs = append(errs, fmt.Errorf("the title can have at most %d characters", maxTitleText))
		}
		d["title"] = title
	}
	if in.Language != nil {
		if _, ok := c.cat.Languages[*in.Language]; !ok {
			errs = append(errs, fmt.Errorf("language has to be one of: %s", strings.Join(sortedKeys(c.cat.Languages), ", ")))
		}
		d["language"] = *in.Language
	}
	if in.Seconds != nil {
		if *in.Seconds < minSeconds || *in.Seconds > maxSeconds {
			errs = append(errs, fmt.Errorf("seconds has to be between %d and %d", minSeconds, maxSeconds))
		}
		d["seconds"] = *in.Seconds
	}
	if in.TransitionSpeed != nil {
		if *in.TransitionSpeed < 0.5 || *in.TransitionSpeed > 2 {
			errs = append(errs, errors.New("transition_speed has to be between 0.5 and 2"))
		}
		d["transitionSpeed"] = *in.TransitionSpeed
	}
	errs = append(errs, c.look(d, in))
	if in.ShuffleMix {
		d["seed"] = float64(newSeed())
	}
	if in.Music != nil {
		errs = append(errs, c.music(d, *in.Music))
	}
	return errors.Join(errs...)
}

// look changes the theme like the design panel of the editor does.
func (c *checker) look(d draft, in projectSettings) error {
	theme := d.theme()
	current, _ := theme["design"].(string)
	if c.cat.design(current) == nil {
		current = c.cat.DefaultDesign
	}
	if in.Design != nil || in.Preset != nil {
		key := current
		if in.Design != nil {
			key = *in.Design
		}
		design := c.cat.design(key)
		if design == nil {
			return fmt.Errorf("design has to be one of: %s", strings.Join(c.cat.designKeys(), ", "))
		}
		preset := &design.Presets[0]
		if in.Preset != nil {
			if preset = design.preset(*in.Preset); preset == nil {
				keys := make([]string, len(design.Presets))
				for i, p := range design.Presets {
					keys[i] = p.Key
				}
				return fmt.Errorf("the design %q has the presets: %s", key, strings.Join(keys, ", "))
			}
		}
		next := clone(preset.Theme)
		// What somebody chose stays, see chosenLook and lookFor in themes.js. The transition only does when it isn't the
		// one the old design starts with.
		for _, k := range []string{"pictures", "logo"} {
			if v, ok := theme[k]; ok {
				next[k] = v
			}
		}
		if t, ok := theme["transition"]; ok && (key == current || t != c.cat.design(current).Presets[0].Theme["transition"]) {
			next["transition"] = t
		}
		// Another preset of the same design keeps the font, another design brings its own.
		if key == current && !design.FixedFont {
			if f, ok := theme["font"]; ok {
				next["font"] = f
			}
		}
		theme = next
		d["theme"] = theme
	}
	design := c.cat.design(theme["design"].(string))

	if in.Font != nil {
		if design.FixedFont {
			return fmt.Errorf("the design %q always uses its own font", design.Key)
		}
		if _, ok := c.cat.Fonts[*in.Font]; !ok {
			return fmt.Errorf("font has to be one of: %s", strings.Join(sortedKeys(c.cat.Fonts), ", "))
		}
		theme["font"] = *in.Font
	}
	if len(in.Colors) > 0 {
		if theme["element"] == "all" {
			return errors.New("this preset gives every slide its own colors, pick another preset to change them")
		}
		for key, color := range in.Colors {
			if _, ok := c.cat.ColorKeys[key]; !ok {
				return fmt.Errorf("colors can have the keys: %s", strings.Join(sortedKeys(c.cat.ColorKeys), ", "))
			}
			if !hexColor.MatchString(color) {
				return fmt.Errorf("the color for %s has to be a hex color like #ff8800", key)
			}
			theme[key] = strings.ToLower(color)
		}
	}
	for key, on := range in.Toggles {
		known := false
		for _, t := range design.Toggles {
			known = known || t == key
		}
		if !known {
			return fmt.Errorf("the design %q has the toggles: %s", design.Key, strings.Join(design.Toggles, ", "))
		}
		theme[key] = on
	}
	if in.Transition != nil {
		if !c.cat.hasTransition(*in.Transition) {
			return fmt.Errorf("%q isn't a transition, see the guide", *in.Transition)
		}
		theme["transition"] = *in.Transition
	}
	if in.Pictures != nil {
		if *in.Pictures != "design" && *in.Pictures != "square" {
			return errors.New("pictures has to be design or square")
		}
		theme["pictures"] = *in.Pictures
	}
	if in.CoverPicture != nil {
		if *in.CoverPicture != "design" && *in.CoverPicture != "square" && *in.CoverPicture != "whole" {
			return errors.New("cover_picture has to be design, square or whole")
		}
		theme["logo"] = *in.CoverPicture
	}
	return nil
}

func (c *checker) music(d draft, in musicInput) error {
	music := d.music()
	switch in.Source {
	case "track":
		track := in.Track
		// The name works too.
		for path, label := range c.cat.Tracks {
			if strings.EqualFold(label, track) {
				track = path
			}
		}
		if _, ok := c.cat.Tracks[track]; !ok {
			return fmt.Errorf("track has to be one of: %s", strings.Join(sortedKeys(c.cat.Tracks), ", "))
		}
		music["source"], music["track"] = "track", track
	case "song":
		if !strings.HasPrefix(in.Song, "song-") || !c.assets[in.Song] {
			return errors.New("song has to be the id of a song of this wrapped. Add one with add_file_from_url, upload_file or get_upload_link first")
		}
		name, err := text(in.Name, 120)
		if err != nil {
			return fmt.Errorf("name %w", err)
		}
		music["source"], music["asset"], music["name"] = "custom", in.Song, name
	case "none":
		music["source"] = "none"
	default:
		return errors.New("music source has to be track, song or none")
	}
	if in.Start != nil {
		if *in.Start < 0 {
			return errors.New("music start can't be negative")
		}
		music["start"] = *in.Start
	}
	return nil
}
