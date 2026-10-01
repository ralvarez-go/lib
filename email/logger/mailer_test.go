package logger

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"unicode/utf8"

	email "github.com/ralvarezdev/email"
)

func TestTruncateRunes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, in, want string
		n              int
	}{
		{"short ascii", "hello", "hello", 10},
		{"exact", "hello", "hello", 5},
		{"ascii cut", "hello world", "hello…", 5},
		{"multibyte exact", "ééééé", "ééééé", 5},
		{"multibyte cut", "éééééé", "ééééé…", 5},
		{"emoji cut", "😀😀😀", "😀😀…", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := truncateRunes(tt.in, tt.n)
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("result is not valid UTF-8: %q", got)
			}
		})
	}
}

func TestMailer_SendTruncatesMultibyteTextOnRuneBoundary(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	m := NewMailer(slog.New(slog.NewTextHandler(&buf, nil)))
	to, err := email.NewAddress("a@example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	// 3-byte runes: byte 200 falls mid-rune.
	text := strings.Repeat("€", 300)
	msg := email.Message{
		MessageID: "",
		ReplyTo:   nil,
		From:      email.Address{},
		Subject:   "",
		HTML:      "",
		Text:      text,
		To:        []email.Address{to},
		CC:        nil,
		BCC:       nil,
	}
	if err := m.Send(context.Background(), msg); err != nil {
		t.Fatalf("send: %v", err)
	}
	want := strings.Repeat("€", textPreviewLen) + textPreviewEllipsis
	if !strings.Contains(buf.String(), want) {
		t.Fatalf("log missing rune-aligned preview: %s", buf.String())
	}
	if strings.Contains(buf.String(), "�") {
		t.Fatalf("log contains replacement char: %s", buf.String())
	}
}

func TestMailer_PreviewRunes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		wantContains string
		wantAbsent   string
		opts         []Option
	}{
		{"default keeps 200", strings.Repeat("a", textPreviewLen) + textPreviewEllipsis, "", nil},
		{"custom", "aaaaa" + textPreviewEllipsis, "aaaaaa", []Option{WithPreviewRunes(5)}},
		{"negative disables", logKeyTextPreview + `=""`, "aaa", []Option{WithPreviewRunes(-1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			m := NewMailer(slog.New(slog.NewTextHandler(&buf, nil)), tt.opts...)
			to, err := email.NewAddress("a@example.com", "")
			if err != nil {
				t.Fatal(err)
			}
			msg := email.Message{ //nolint:exhaustruct_v5 // partial on purpose
				To:   []email.Address{to},
				Text: strings.Repeat("a", 300),
			}
			if err := m.Send(context.Background(), msg); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(buf.String(), tt.wantContains) {
				t.Fatalf("missing %q in %s", tt.wantContains, buf.String())
			}
			if tt.wantAbsent != "" && strings.Contains(buf.String(), tt.wantAbsent) {
				t.Fatalf("unexpected %q in %s", tt.wantAbsent, buf.String())
			}
		})
	}
}
