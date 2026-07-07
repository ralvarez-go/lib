// Package migrations embeds webpush's database schema migrations so consuming
// applications can apply them without copying SQL files into their own tree.
//
// For one-call application use the higher-level webpush/migrate package. Use
// FS directly only when integrating with non-goose tooling (atlas, dbmate, …);
// importing this package alone does not pull in goose.
package migrations

import "embed"

// FS holds webpush's goose-formatted SQL migrations, ordered by filename.
//
//go:embed *.sql
var FS embed.FS
