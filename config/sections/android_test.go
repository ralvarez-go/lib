package sections

import (
	"slices"
	"strings"
	"testing"
)

const (
	testReleaseFingerprint = "aa:bb:cc:dd:ee:ff:00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff:00:11:22:33:44:55:66:77:88:99"
	testDebugFingerprint   = "11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff:00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff:00"
)

func TestAndroidAssetLinksDefaultsAndStatements(t *testing.T) {
	t.Parallel()

	cfg := AndroidAssetLinks{
		SHA256CertFingerprints:      []string{" " + testReleaseFingerprint + " ", ""},
		DebugSHA256CertFingerprints: []string{testDebugFingerprint},
	}.WithDefaults("app.example.main", "app.example.main.debug")

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got := cfg.AssetLinkStatements()
	if len(got) != 2 {
		t.Fatalf("len(statements) = %d, want 2", len(got))
	}
	if got[0].Target.PackageName != "app.example.main" ||
		got[0].Target.Namespace != "android_app" ||
		!slices.Equal(got[0].Target.SHA256CertFingerprints, []string{strings.ToUpper(testReleaseFingerprint)}) {
		t.Fatalf("release statement = %+v", got[0])
	}
	wantRelations := []AssetLinkRelation{
		"delegate_permission/common.handle_all_urls",
		"delegate_permission/common.get_login_creds",
	}
	if !slices.Equal(got[0].Relation, wantRelations) {
		t.Fatalf("relations = %v, want %v", got[0].Relation, wantRelations)
	}
	if got[1].Target.PackageName != "app.example.main.debug" ||
		!slices.Equal(got[1].Target.SHA256CertFingerprints, []string{strings.ToUpper(testDebugFingerprint)}) {
		t.Fatalf("debug statement = %+v", got[1])
	}
}

func TestAndroidAssetLinksUnconfiguredAndValidation(t *testing.T) {
	t.Parallel()

	var empty AndroidAssetLinks
	if err := empty.Validate(); err != nil {
		t.Fatalf("Validate empty: %v", err)
	}
	if got := empty.AssetLinkStatements(); len(got) != 0 {
		t.Fatalf("empty statements = %+v, want empty", got)
	}

	cases := []struct {
		name string
		cfg  AndroidAssetLinks
	}{
		{
			name: "missing release package",
			cfg:  AndroidAssetLinks{SHA256CertFingerprints: []string{testReleaseFingerprint}},
		},
		{
			name: "short fingerprint",
			cfg:  AndroidAssetLinks{PackageName: "app.example.main", SHA256CertFingerprints: []string{"AA:BB"}},
		},
		{
			name: "non-hex debug fingerprint",
			cfg: AndroidAssetLinks{
				DebugPackageName:            "app.example.main.debug",
				DebugSHA256CertFingerprints: []string{"ZZ:" + testDebugFingerprint[3:]},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if err := tc.cfg.Validate(); err == nil {
				t.Fatalf("Validate(%+v) = nil, want error", tc.cfg)
			}
		})
	}
}
