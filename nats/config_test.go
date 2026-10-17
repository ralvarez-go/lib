package natskit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInboxPrefix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		want    string
		cfg     Config
		wantErr bool
	}{
		{name: "per user by default", cfg: Config{User: "finance"}, want: "_INBOX.finance"},
		{name: "library default without a user", cfg: Config{}, want: ""},
		{name: "explicit wins", cfg: Config{User: "finance", InboxPrefix: "_INBOX.custom"}, want: "_INBOX.custom"},
		{name: "a dot in the user", cfg: Config{User: "a.b"}, want: "_INBOX.a.b"},
		{name: "wildcard user", cfg: Config{User: "a*"}, wantErr: true},
		{name: "tail wildcard user", cfg: Config{User: ">"}, wantErr: true},
		{name: "space in user", cfg: Config{User: "a b"}, wantErr: true},
		{name: "empty token", cfg: Config{User: "a..b"}, wantErr: true},
		{name: "trailing dot", cfg: Config{InboxPrefix: "_INBOX.a."}, wantErr: true},
		{name: "explicit wildcard", cfg: Config{InboxPrefix: "_INBOX.>"}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := tc.cfg.inboxPrefix()
			if tc.wantErr {
				require.Error(t, err)

				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
