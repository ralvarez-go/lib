// Package sections holds the configuration sections the services share: the
// identity client, NATS, the notifier, SMTP, Web Push, Valkey and the
// credential registry.
//
// Each section is a plain struct with the mapstructure tags a service already
// binds, its constants, the defaults that do not depend on the application and
// the validation that couples one section to another. A service embeds them in
// its own config struct and keeps only its environment prefix, its defaults and
// its application-specific fields, so the same rule is not written twice.
package sections
