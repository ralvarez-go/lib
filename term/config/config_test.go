package config_test

import (
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/ralvarezdev/termkit"
	"github.com/ralvarezdev/termkit/config"
	"github.com/ralvarezdev/termkit/session"
)

const sample = `
termkit:
  keys:
    picker_quit: [x]
    close: [esc, ctrl+w]
  session:
    picker_title: Pick a report
    confirm_prompt: "Really run %s?"
    max_recent: 5
    disable_mouse: true
  form:
    none_label: "-"
    secret_names: [pin]
    file_names: [input]
    textarea_names: [body]
    filter_threshold: 3
`

func load(t *testing.T, doc string) config.Settings {
	t.Helper()

	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(strings.NewReader(doc)); err != nil {
		t.Fatalf("ReadConfig: %v", err)
	}
	settings, err := config.Load(v, "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return settings
}

func TestApplyWritesSettingsOntoSessionConfig(t *testing.T) {
	t.Parallel()

	settings := load(t, sample)

	cfg := session.Config{Title: "app", MaxRecent: 99}
	if err := settings.Apply(&cfg); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if cfg.PickerTitle != "Pick a report" || cfg.ConfirmPrompt != "Really run %s?" {
		t.Errorf("strings not applied: %+v", cfg)
	}
	if cfg.MaxRecent != 5 || !cfg.DisableMouse {
		t.Errorf("MaxRecent = %d DisableMouse = %v", cfg.MaxRecent, cfg.DisableMouse)
	}
	if cfg.Form.NoneLabel != "-" || cfg.Form.FilterThreshold != 3 {
		t.Errorf("form = %+v", cfg.Form)
	}
	if len(cfg.Fields.SecretNames) != 1 || cfg.Fields.SecretNames[0] != "pin" {
		t.Errorf("secret names = %v", cfg.Fields.SecretNames)
	}
	if len(cfg.Fields.FileNames) != 1 || cfg.Fields.FileNames[0] != "input" {
		t.Errorf("file names = %v", cfg.Fields.FileNames)
	}
	if len(cfg.Fields.TextAreaNames) != 1 || cfg.Fields.TextAreaNames[0] != "body" {
		t.Errorf("text area names = %v", cfg.Fields.TextAreaNames)
	}
	if cfg.Keys == nil || !termkit.Matches(cfg.Keys.PickerQuit, "x") || !termkit.Matches(cfg.Keys.Close, "ctrl+w") {
		t.Errorf("keys not rebound: %+v", cfg.Keys)
	}
	if termkit.Matches(cfg.Keys.PickerQuit, "q") {
		t.Error("q should no longer quit the picker")
	}
}

func TestApplyLeavesUnsetFieldsAlone(t *testing.T) {
	t.Parallel()

	settings := load(t, "other: {a: 1}\n")

	cfg := session.Config{PickerTitle: "mine", MaxRecent: 7}
	if err := settings.Apply(&cfg); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if cfg.PickerTitle != "mine" || cfg.MaxRecent != 7 || cfg.Keys != nil {
		t.Fatalf("cfg = %+v, want untouched", cfg)
	}
}

func TestApplyRejectsBadKeysAndPalette(t *testing.T) {
	t.Parallel()

	cfg := session.Config{}
	if err := load(t, "termkit: {keys: {nope: [x]}}\n").Apply(&cfg); err == nil {
		t.Error("an unknown key binding should fail")
	}
	if err := load(t, "termkit: {keys: {close: []}}\n").Apply(&cfg); err == nil {
		t.Error("an empty key list should fail")
	}
	if err := load(t, "termkit: {palette: neon}\n").Apply(&cfg); err == nil {
		t.Error("an unknown palette should fail")
	}
}

// TestApplySwitchesThePalette changes process-global state, so it can't run in
// parallel with tests that read the palette.
//
//nolint:paralleltest // SetPalette is process-global
func TestApplySwitchesThePalette(t *testing.T) {
	t.Cleanup(func() { termkit.SetPalette(termkit.TokyoNight) })

	cfg := session.Config{}
	if err := load(t, "termkit: {palette: catppuccin}\n").Apply(&cfg); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if termkit.ColorAccent != termkit.Catppuccin.Accent {
		t.Fatalf("accent = %v, want catppuccin's", termkit.ColorAccent)
	}
}
