package sections

import (
	"fmt"
	"regexp"
	"strings"
)

// AssetLinkRelation identifies a relation declared in Android Digital Asset Links.
type AssetLinkRelation string

// Digital Asset Links relations supported for native Android apps.
const (
	AssetLinkHandleAllURLs AssetLinkRelation = "delegate_permission/common.handle_all_urls"
	AssetLinkGetLoginCreds AssetLinkRelation = "delegate_permission/common.get_login_creds"
)

// AssetLinksNamespace is the target namespace for Android apps in assetlinks.json.
const AssetLinksNamespace = "android_app"

const assetLinksMaxEntries = 2

// sha256FingerprintPattern matches a 32-byte SHA-256 certificate fingerprint in
// colon-separated hexadecimal form as required by Android Digital Asset Links.
var sha256FingerprintPattern = regexp.MustCompile(`^([0-9A-Fa-f]{2}:){31}[0-9A-Fa-f]{2}$`)

// AndroidAssetLinks holds Digital Asset Links settings for a native Android app
// (and an optional debug build with its own package name and signing key).
// When no fingerprints are configured, /.well-known/assetlinks.json answers 404.
type AndroidAssetLinks struct {
	// PackageName is the release Android applicationId.
	PackageName string `mapstructure:"package_name"`
	// DebugPackageName is the optional debug Android applicationId.
	DebugPackageName string `mapstructure:"debug_package_name"`
	// SHA256CertFingerprints lists colon-separated 32-byte SHA-256 signing
	// certificate fingerprints for PackageName.
	SHA256CertFingerprints []string `mapstructure:"sha256_cert_fingerprints"`
	// DebugSHA256CertFingerprints lists colon-separated 32-byte SHA-256 signing
	// certificate fingerprints for DebugPackageName.
	DebugSHA256CertFingerprints []string `mapstructure:"debug_sha256_cert_fingerprints"`
}

// AssetLinkStatement is one entry of /.well-known/assetlinks.json.
type AssetLinkStatement struct {
	Target   AssetLinkTarget     `json:"target"`
	Relation []AssetLinkRelation `json:"relation"`
}

// AssetLinkTarget identifies an Android app in /.well-known/assetlinks.json.
type AssetLinkTarget struct {
	Namespace              string   `json:"namespace"`
	PackageName            string   `json:"package_name"`
	SHA256CertFingerprints []string `json:"sha256_cert_fingerprints"`
}

// WithDefaults fills empty package names from the application's release and
// debug Android applicationIds.
func (c AndroidAssetLinks) WithDefaults(packageName, debugPackageName string) AndroidAssetLinks {
	if strings.TrimSpace(c.PackageName) == "" {
		c.PackageName = packageName
	}
	if strings.TrimSpace(c.DebugPackageName) == "" {
		c.DebugPackageName = debugPackageName
	}

	return c
}

// Validate checks package names and SHA-256 certificate fingerprint syntax.
func (c AndroidAssetLinks) Validate() error {
	if err := validateAssetLinkEntry("android", c.PackageName, c.SHA256CertFingerprints); err != nil {
		return err
	}

	return validateAssetLinkEntry("android.debug", c.DebugPackageName, c.DebugSHA256CertFingerprints)
}

// AssetLinkStatements builds the Digital Asset Links statements to serve at
// /.well-known/assetlinks.json. Entries with no fingerprints are omitted, so an
// unconfigured deployment returns an empty slice.
func (c AndroidAssetLinks) AssetLinkStatements() []AssetLinkStatement {
	out := make([]AssetLinkStatement, 0, assetLinksMaxEntries)
	if stmt, ok := buildAssetLinkStatement(c.PackageName, c.SHA256CertFingerprints); ok {
		out = append(out, stmt)
	}
	if stmt, ok := buildAssetLinkStatement(c.DebugPackageName, c.DebugSHA256CertFingerprints); ok {
		out = append(out, stmt)
	}

	return out
}

func validateAssetLinkEntry(prefix, pkg string, fingerprints []string) error {
	cleaned := normalizeFingerprints(fingerprints)
	if len(cleaned) == 0 {
		return nil
	}
	if strings.TrimSpace(pkg) == "" {
		return fmt.Errorf("%s_package_name is required when fingerprints are configured", prefix)
	}
	for _, fp := range cleaned {
		if !sha256FingerprintPattern.MatchString(fp) {
			return fmt.Errorf("%s_sha256_cert_fingerprints: invalid SHA-256 fingerprint %q", prefix, fp)
		}
	}

	return nil
}

func buildAssetLinkStatement(pkg string, fingerprints []string) (AssetLinkStatement, bool) {
	cleaned := normalizeFingerprints(fingerprints)
	pkg = strings.TrimSpace(pkg)
	if pkg == "" || len(cleaned) == 0 {
		return AssetLinkStatement{}, false
	}

	return AssetLinkStatement{
		Relation: []AssetLinkRelation{AssetLinkHandleAllURLs, AssetLinkGetLoginCreds},
		Target: AssetLinkTarget{
			Namespace:              AssetLinksNamespace,
			PackageName:            pkg,
			SHA256CertFingerprints: cleaned,
		},
	}, true
}

func normalizeFingerprints(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		out = append(out, strings.ToUpper(trimmed))
	}

	return out
}
