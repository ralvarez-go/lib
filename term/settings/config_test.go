package settings_test

import (
	"fmt"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/session"
	"go.ralva.dev/lib/term/settings"
)

type yamlUnmarshaler struct {
	data map[string]any
}

func (y yamlUnmarshaler) Unmarshal(key string, out any) error {
	val, ok := y.data[key]
	if !ok {
		return nil
	}

	return decodeMapstructure(val, reflect.ValueOf(out).Elem())
}

// decodeMapstructure fills dst from a decoded YAML map using mapstructure tags,
// avoiding pulling mapstructure or viper into lib/term for tests.
func decodeMapstructure(src any, dst reflect.Value) error {
	m, ok := src.(map[string]any)
	if !ok {
		return fmt.Errorf("expected map, got %T", src)
	}
	t := dst.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("mapstructure")
		if tag == "" || tag == "-" {
			continue
		}
		v, exists := m[tag]
		if !exists {
			continue
		}
		fv := dst.Field(i)
		switch fv.Kind() {
		case reflect.Struct:
			if err := decodeMapstructure(v, fv); err != nil {
				return err
			}
		case reflect.Map:
			rawMap, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: expected map, got %T", tag, v)
			}
			out := make(map[string][]string, len(rawMap))
			for k, item := range rawMap {
				slice, err := toStringSlice(item)
				if err != nil {
					return err
				}
				out[k] = slice
			}
			fv.Set(reflect.ValueOf(out))
		case reflect.Slice:
			slice, err := toStringSlice(v)
			if err != nil {
				return err
			}
			fv.Set(reflect.ValueOf(slice))
		case reflect.String:
			fv.SetString(v.(string))
		case reflect.Int:
			fv.SetInt(int64(v.(int)))
		case reflect.Bool:
			fv.SetBool(v.(bool))
		default:
			return fmt.Errorf("%s: unsupported kind %s", tag, fv.Kind())
		}
	}

	return nil
}

func toStringSlice(v any) ([]string, error) {
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("expected slice, got %T", v)
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.(string)
	}

	return out, nil
}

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

func load(t *testing.T, doc string) settings.Settings {
	t.Helper()

	var raw map[string]any
	if err := yaml.Unmarshal([]byte(doc), &raw); err != nil {
		t.Fatalf("yaml.Unmarshal: %v", err)
	}
	got, err := settings.Load(yamlUnmarshaler{data: raw}, "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return got
}

func TestApplyWritesSettingsOntoSessionConfig(t *testing.T) {
	t.Parallel()

	got := load(t, sample)

	cfg := session.Config{Title: "app", MaxRecent: 99}
	if err := got.Apply(&cfg); err != nil {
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
	if cfg.Keys == nil || !term.Matches(cfg.Keys.PickerQuit, "x") || !term.Matches(cfg.Keys.Close, "ctrl+w") {
		t.Errorf("keys not rebound: %+v", cfg.Keys)
	}
	if term.Matches(cfg.Keys.PickerQuit, "q") {
		t.Error("q should no longer quit the picker")
	}
}

func TestApplyLeavesUnsetFieldsAlone(t *testing.T) {
	t.Parallel()

	got := load(t, "other: {a: 1}\n")

	cfg := session.Config{PickerTitle: "mine", MaxRecent: 7}
	if err := got.Apply(&cfg); err != nil {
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

func TestApplySetsTheSessionColors(t *testing.T) {
	t.Parallel()

	cfg := session.Config{}
	if err := load(t, "termkit: {palette: catppuccin}\n").Apply(&cfg); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if cfg.Colors != termformat.Catppuccin {
		t.Fatalf("colors = %v, want catppuccin's", cfg.Colors)
	}
}
