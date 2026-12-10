package core

import (
	"context"
	"regexp"
	"slices"
	"strings"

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
}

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
		if err := store.SetAppearance(ctx, t.Tx, ap); err != nil {
			return err
		}
		out = ap
		return t.log(ctx, store.Event{Kind: store.EvInstance, Entity: "instance", Field: "appearance",
			NewValue: "colours " + ap.ColourMode + "; hidden: " +
				strings.Join(append(slices.Clone(ap.HiddenGroups), ap.HiddenColours...), " ")})
	})
	return out, err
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
