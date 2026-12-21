// Package starter is the theme "starter": a small theme that uses every theme feature, so switching themes, the
// "enable the module and switch" prompt, theme settings, theme blocks and starters have something real to run on.
// README.md is the reference for new themes. It defines the page frame (frame/start, frame/end) and styles the blog.
package starter

import (
	"context"
	"embed"
	"strconv"

	"openholm.com/core/module"
	"openholm.com/core/themekit"
)

// The whole package directory is embedded, Go sources included, so "openholm theme copy" keeps the Go logic.
//
//go:embed *
var files embed.FS

// New returns the theme.
func New() module.Theme { return themekit.New(files, register) }

func register(r module.ThemeRegistrar) error {
	r.PrepareBlock("starter-pricing", preparePricing)
	r.DeriveSettings(derive)
	return nil
}

// preparePricing counts the plans into cols, which the template turns into the number of grid columns.
func preparePricing(_ context.Context, data map[string]any) (map[string]any, error) {
	plans, _ := data["plans"].([]any)
	data["cols"] = len(plans)
	return data, nil
}

// derive adds accentInk, the text colour that reads on the accent (the header band): dark on a light accent,
// white otherwise or when the accent is not #rrggbb.
func derive(values map[string]any) map[string]any {
	ink := "#ffffff"
	if s, _ := values["accent"].(string); len(s) == 7 && s[0] == '#' {
		if n, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			r, g, b := float64(n>>16&0xff), float64(n>>8&0xff), float64(n&0xff)
			if (0.299*r+0.587*g+0.114*b)/255 > 0.6 {
				ink = "#111111"
			}
		}
	}
	return map[string]any{"accentInk": ink}
}
