// Package migrations carries the database schema inside the binary
// (PLAN_KUBERNETES K2, decision #116).
//
// This file lives among the .sql files because //go:embed can only reach
// files in its own directory and below. The migrate CLI, which still creates
// new migrations here, skips any name that is not NNNNNN_title.up/down.sql.
package migrations

import "embed"

// FS holds every migration, read at COMPILE time: C++23's #embed, for a
// whole folder. The image that runs the code is then the image that knows
// the schema, and neither can be deployed without the other.
//
//go:embed *.sql
var FS embed.FS
