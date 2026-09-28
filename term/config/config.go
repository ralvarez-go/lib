// Package config loads termkit's user-tunable settings (key bindings, session
// and form behavior, palette) from a viper instance and applies them to a
// session.Config.
//
// It is a subpackage so viper's dependency tree is only pulled in by CLIs that
// want file/env-driven configuration; the core packages stay plain structs.
// The consumer owns the viper instance (config file, env prefix, flags), so
// this package never picks a file location or format.
//
// A settings block looks like this in YAML:
//
//	termkit:
//	  palette: catppuccin
//	  keys:
//	    picker_quit: [x]
//	    close: [esc, ctrl+w]
//	  session:
//	    picker_title: Pick a report
//	    confirm_prompt: "Really run %s?"
//	    max_recent: 5
//	    disable_mouse: true
//	  form:
//	    none_label: "-"
//	    secret_names: [pin, otp]
package config

import (
	"fmt"

	"github.com/spf13/viper"

	"github.com/ralvarezdev/termkit"
	"github.com/ralvarezdev/termkit/session"
)

type (
	// Settings is the user-tunable subset of termkit's configuration. Every
	// field is optional: a zero value leaves the consumer's own default alone.
	Settings struct {
		// Palette names a built-in palette: "tokyonight" or "catppuccin".
		// Applying it switches the process-wide palette.
		Palette string `mapstructure:"palette"`
		// Keys maps a binding name (see termkit.KeyMap.Bindings) to its keys.
		Keys    map[string][]string `mapstructure:"keys"`
		Form    FormSettings        `mapstructure:"form"`
		Session SessionSettings     `mapstructure:"session"`
	}

	// SessionSettings mirrors the tunable fields of session.Config.
	SessionSettings struct {
		PickerTitle   string `mapstructure:"picker_title"`
		ConfirmPrompt string `mapstructure:"confirm_prompt"`
		ListWidth     int    `mapstructure:"list_width"`
		ListHeight    int    `mapstructure:"list_height"`
		MaxRecent     int    `mapstructure:"max_recent"`
		DisableMouse  bool   `mapstructure:"disable_mouse"`
		Accessible    bool   `mapstructure:"accessible"`
	}

	// FormSettings mirrors form.Options and huhform.Options.
	FormSettings struct {
		NoneLabel       string   `mapstructure:"none_label"`
		Redacted        string   `mapstructure:"redacted"`
		DateHint        string   `mapstructure:"date_hint"`
		SecretNames     []string `mapstructure:"secret_names"`
		DateNames       []string `mapstructure:"date_names"`
		FilterThreshold int      `mapstructure:"filter_threshold"`
	}
)

// Key is the conventional viper key holding a Settings block.
const Key = "termkit"

// palettes are the names a config file may use.
var palettes = map[string]termkit.Palette{
	"tokyonight": termkit.TokyoNight,
	"catppuccin": termkit.Catppuccin,
}

// Load reads the Settings block at key (Key when empty) from v. A missing block
// yields zero Settings.
func Load(v *viper.Viper, key string) (Settings, error) {
	if key == "" {
		key = Key
	}

	var settings Settings
	if err := v.UnmarshalKey(key, &settings); err != nil {
		return Settings{}, fmt.Errorf("load %q settings: %w", key, err)
	}

	return settings, nil
}

// Apply writes the settings onto cfg: set fields override cfg's, unset ones
// leave it alone. It rebinds keys, so an unknown binding name or an empty key
// list is an error, and switches the palette when one is named.
func (s Settings) Apply(cfg *session.Config) error {
	keys := termkit.DefaultKeyMap()
	if cfg.Keys != nil {
		keys = *cfg.Keys
	}
	for name, bound := range s.Keys {
		if err := keys.Rebind(name, bound...); err != nil {
			return fmt.Errorf("keys: %w", err)
		}
	}
	if len(s.Keys) > 0 {
		cfg.Keys = &keys
	}

	if s.Palette != "" {
		palette, ok := palettes[s.Palette]
		if !ok {
			return fmt.Errorf("unknown palette %q", s.Palette)
		}
		termkit.SetPalette(palette)
	}

	s.Session.apply(cfg)
	s.Form.apply(cfg)

	return nil
}

// apply copies the set session fields onto cfg.
func (s SessionSettings) apply(cfg *session.Config) {
	setString(&cfg.PickerTitle, s.PickerTitle)
	setString(&cfg.ConfirmPrompt, s.ConfirmPrompt)
	setInt(&cfg.ListWidth, s.ListWidth)
	setInt(&cfg.ListHeight, s.ListHeight)
	setInt(&cfg.MaxRecent, s.MaxRecent)
	cfg.DisableMouse = cfg.DisableMouse || s.DisableMouse
	cfg.Accessible = cfg.Accessible || s.Accessible
}

// apply copies the set form fields onto cfg.
func (f FormSettings) apply(cfg *session.Config) {
	setString(&cfg.Form.NoneLabel, f.NoneLabel)
	setString(&cfg.Form.Redacted, f.Redacted)
	setString(&cfg.Form.DateHint, f.DateHint)
	setInt(&cfg.Form.FilterThreshold, f.FilterThreshold)
	cfg.Fields.SecretNames = append(cfg.Fields.SecretNames, f.SecretNames...)
	cfg.Fields.DateNames = append(cfg.Fields.DateNames, f.DateNames...)
}

func setString(dst *string, value string) {
	if value != "" {
		*dst = value
	}
}

func setInt(dst *int, value int) {
	if value > 0 {
		*dst = value
	}
}
