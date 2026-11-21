// Package settings loads term's user-tunable settings (key bindings, session
// and form behavior, palette) from a viper instance and applies them to a
// session.Config.
//
// It only reads: the consumer owns the viper instance and the file it came
// from. The last choices a user makes at the prompt are a different thing and
// belong to prefs, which stores them.
//
// It is a subpackage so viper's dependency tree is only pulled in by CLIs that
// want file/env-driven configuration; the core packages stay plain structs.
// The consumer owns the viper instance (config file, env prefix, flags), so
// this package never picks a file location or format.
//
// A settings block looks like this in YAML:
//
//	term:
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
package settings

import (
	"fmt"

	"github.com/spf13/viper"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/session"
)

type (
	// Settings is the user-tunable subset of term's configuration. Every
	// field is optional: a zero value leaves the consumer's own default alone.
	Settings struct {
		// Palette names a built-in theme: "tokyonight" or "catppuccin".
		// Applying it sets the session's Colors.
		Palette string `mapstructure:"palette"`
		// Keys maps a binding name (see term.KeyMap.Bindings) to its keys.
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

	// FormSettings mirrors form.Options and huh.Options.
	FormSettings struct {
		NoneLabel       string   `mapstructure:"none_label"`
		Redacted        string   `mapstructure:"redacted"`
		DateHint        string   `mapstructure:"date_hint"`
		SecretNames     []string `mapstructure:"secret_names"`
		DateNames       []string `mapstructure:"date_names"`
		FileNames       []string `mapstructure:"file_names"`
		TextAreaNames   []string `mapstructure:"textarea_names"`
		FilterThreshold int      `mapstructure:"filter_threshold"`
	}
)

// Key is the conventional viper key holding a Settings block.
const Key = "termkit"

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
// list is an error, and sets the session colors when one is named.
func (s Settings) Apply(cfg *session.Config) error {
	keys := term.DefaultKeyMap()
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
		theme, ok := termformat.ThemeFor(s.Palette)
		if !ok {
			return fmt.Errorf("unknown palette %q", s.Palette)
		}
		cfg.Colors = theme
	}

	s.Session.apply(cfg)
	s.Form.apply(cfg)

	return nil
}

// apply copies the set session fields onto cfg.
func (s SessionSettings) apply(cfg *session.Config) {
	setIfSet(&cfg.PickerTitle, s.PickerTitle, "")
	setIfSet(&cfg.ConfirmPrompt, s.ConfirmPrompt, "")
	setIfSet(&cfg.ListWidth, s.ListWidth, 0)
	setIfSet(&cfg.ListHeight, s.ListHeight, 0)
	setIfSet(&cfg.MaxRecent, s.MaxRecent, 0)
	cfg.DisableMouse = cfg.DisableMouse || s.DisableMouse
	cfg.Accessible = cfg.Accessible || s.Accessible
}

// apply copies the set form fields onto cfg.
func (f FormSettings) apply(cfg *session.Config) {
	setIfSet(&cfg.Form.NoneLabel, f.NoneLabel, "")
	setIfSet(&cfg.Form.Redacted, f.Redacted, "")
	setIfSet(&cfg.Form.DateHint, f.DateHint, "")
	setIfSet(&cfg.Form.FilterThreshold, f.FilterThreshold, 0)
	cfg.Fields = cfg.Fields.
		WithSecretNames(f.SecretNames...).
		WithDateNames(f.DateNames...).
		WithFileNames(f.FileNames...).
		WithTextAreaNames(f.TextAreaNames...)
}

// setIfSet writes value onto dst unless it equals zero, so an unset config
// field leaves the consumer's own default alone.
func setIfSet[T comparable](dst *T, value, zero T) {
	if value != zero {
		*dst = value
	}
}
