package core

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/33313/campfire/internal/store"
)

// How bucket icons and colours are offered is an instance administrator's
// choice (DEV-79). It hides from pickers only: a key a bucket already carries
// stays valid, so nothing stored is ever orphaned by it.

// AppearancePatch leaves a nil field alone.
type AppearancePatch struct {
	ColourMode    *string   `json:"colourMode,omitempty"`
	HiddenGroups  *[]string `json:"hiddenGroups,omitempty"`
	HiddenColours *[]string `json:"hiddenColours,omitempty"`
	Title         *string   `json:"title,omitempty"`
}

// maxTabTitle is the most a tab title may be, in characters: a tab shows far
// fewer.
const maxTabTitle = 60

// Appearance is anyone's to read, signed in or not: the pickers need it, and
// it says nothing about what the instance holds.
func (s *Service) Appearance(ctx context.Context) (store.Appearance, error) {
	ap, err := store.GetAppearance(ctx, s.DB.R)
	return ap, mapErr(err)
}

func (s *Service) SetAppearance(ctx context.Context, a Actor, p AppearancePatch) (store.Appearance, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return store.Appearance{}, err
	}
	var out store.Appearance
	err := s.write(ctx, a, func(t *wtx) error {
		ap, err := store.GetAppearance(ctx, t.Tx)
		if err != nil {
			return err
		}
		if p.ColourMode != nil {
			if !slices.Contains([]string{"palette", "hex", "off"}, *p.ColourMode) {
				return invalidField("colourMode", "the colour mode is palette, hex or off")
			}
			ap.ColourMode = *p.ColourMode
		}
		if p.HiddenGroups != nil {
			if ap.HiddenGroups, err = subset("hiddenGroups", *p.HiddenGroups, store.BucketIconGroups); err != nil {
				return err
			}
		}
		if p.HiddenColours != nil {
			if ap.HiddenColours, err = subset("hiddenColours", *p.HiddenColours, store.BucketColours); err != nil {
				return err
			}
		}
		if p.Title != nil {
			title := strings.TrimSpace(*p.Title)
			switch {
			case utf8.RuneCountInString(title) > maxTabTitle:
				return invalidField("title", "a title is at most %d characters", maxTabTitle)
			case strings.ContainsFunc(title, unicode.IsControl):
				return invalidField("title", "a title is one line of text")
			}
			if title != ap.Title {
				if err := t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "title",
					OldValue: ap.Title, NewValue: title}); err != nil {
					return err
				}
			}
			ap.Title = title
		}
		if err := store.SetAppearance(ctx, t.Tx, ap); err != nil {
			return err
		}
		out = ap
		if p.ColourMode == nil && p.HiddenGroups == nil && p.HiddenColours == nil {
			return nil
		}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "appearance",
			NewValue: "colours " + ap.ColourMode + "; hidden: " +
				strings.Join(append(slices.Clone(ap.HiddenGroups), ap.HiddenColours...), " ")})
	})
	return out, err
}

// The browser tab's icon (DEV-178) is an instance administrator's to replace.
// Anyone may read it, signed in or not, as the sign-in screen shows it too.

// maxTabIcon bounds a tab icon. A browser draws one at 16 to 32 pixels.
const maxTabIcon = 512 << 10

// tabIconTypes are the pictures a browser takes as a tab icon. The bytes
// decide which it is, not what the client says it sent.
var tabIconTypes = map[string]bool{
	"image/png": true, "image/gif": true, "image/webp": true, "image/jpeg": true,
}

// tabIconType says what data is as a tab icon, or "" if it is not one. An SVG
// is a document that can run script: it is taken because it is only ever
// served sandboxed, so a browser draws it and runs nothing in it.
func tabIconType(data []byte) string {
	if kind := http.DetectContentType(data); tabIconTypes[kind] {
		return kind
	}
	if bytes.HasPrefix(data, []byte("\x00\x00\x01\x00")) {
		return "image/x-icon"
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	// Only the root element's name matters, and it is ASCII in any encoding
	// an SVG declares.
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		if el, ok := tok.(xml.StartElement); ok {
			if el.Name.Local == "svg" {
				return "image/svg+xml"
			}
			return ""
		}
	}
}

func (s *Service) SetTabIcon(ctx context.Context, a Actor, data []byte) (store.Appearance, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return store.Appearance{}, err
	}
	if len(data) > maxTabIcon {
		return store.Appearance{}, invalidField("icon", "an icon is at most %s", size(maxTabIcon))
	}
	kind := tabIconType(data)
	if kind == "" {
		return store.Appearance{}, invalidField("icon", "an icon is a PNG, ICO, SVG, GIF, WebP or JPEG")
	}
	return s.writeTabIcon(ctx, a, store.Image{ContentType: kind, Data: data})
}

// RemoveTabIcon puts Campfire's mark back.
func (s *Service) RemoveTabIcon(ctx context.Context, a Actor) (store.Appearance, error) {
	if err := RequireInstanceAdmin(a); err != nil {
		return store.Appearance{}, err
	}
	return s.writeTabIcon(ctx, a, store.Image{})
}

func (s *Service) writeTabIcon(ctx context.Context, a Actor, img store.Image) (store.Appearance, error) {
	var out store.Appearance
	err := s.write(ctx, a, func(t *wtx) (err error) {
		if err := store.SetTabIcon(ctx, t.Tx, img, t.now); err != nil {
			return err
		}
		if out, err = store.GetAppearance(ctx, t.Tx); err != nil {
			return err
		}
		kind := img.ContentType
		if kind == "" {
			kind = "none"
		}
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "icon", NewValue: kind})
	})
	return out, err
}

func (s *Service) TabIcon(ctx context.Context) (store.Image, error) {
	img, err := store.TabIcon(ctx, s.DB.R)
	return img, mapErr(err)
}

// subset keeps the keys of set that are in keys, in set's order, and refuses
// any key set does not have.
func subset(field string, keys, set []string) ([]string, error) {
	out := []string{}
	for _, k := range keys {
		if !slices.Contains(set, k) {
			return nil, invalidField(field, "%q is not a known option", k)
		}
	}
	for _, k := range set {
		if slices.Contains(keys, k) {
			out = append(out, k)
		}
	}
	return out, nil
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// validColour says whether a bucket may be given c, and gives it back as it
// is stored. A palette key is always valid; #rrggbb only while the instance
// takes it. One that is hard to read on a card is the picker's to warn about,
// not the server's to refuse (DEV-176).
func validColour(ctx context.Context, q store.Q, c string) (string, error) {
	if c == "" || store.ValidColour(c) {
		return c, nil
	}
	if !hexColour.MatchString(c) {
		return "", invalidField("color", "that is not one of the bucket colours")
	}
	ap, err := store.GetAppearance(ctx, q)
	if err != nil {
		return "", err
	}
	if ap.ColourMode != "hex" {
		return "", invalidField("color", "this instance takes only the bucket colours")
	}
	return strings.ToLower(c), nil
}
