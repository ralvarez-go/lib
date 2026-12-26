package sections

// Secrets is a service's credential registry: the config keys that may only
// come from the environment, and the environment variables that accept the
// <VAR>_FILE indirection. Each service keeps its own lists - it prefixes its
// env vars and enables only the sections it binds - and passes them to
// go.ralva.dev/lib/config and its viper package; this type shares the shape
// and the key names of the common entries.
type Secrets struct {
	// Keys are the config keys that carry credentials.
	Keys []string
	// FileVars are the credential env vars that may be supplied as a file.
	FileVars []string
}

// The config keys that carry credentials in the shared sections. A service
// lists the ones it binds in Secrets.Keys.
const (
	KeyAuthSeedPassword      = "auth.seed_password" //nolint:gosec // config key name constant, not a credential
	KeyDatabaseDSN           = "database.dsn"
	KeyIdentityClientSecret  = "identity.client_secret"
	KeyIdentityRevocationDSN = "identity.revocation_dsn"
	KeyNotifierClientSecret  = "notifier.client_secret"
	KeySMTPPassword          = "smtp.password"
	KeySMTPUsername          = "smtp.username"
	KeyValkeyDSN             = "valkey.dsn"
	KeyWebPushPrivateKey     = "push.private_key"
	KeyWebPushPublicKey      = "push.public_key"
)
