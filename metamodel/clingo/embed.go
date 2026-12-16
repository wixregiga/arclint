// Package clingoprogram embeds the canonical, convention, and engine ASP programs.
package clingoprogram

import "embed"

// Files holds the embedded Clingo logic programs.
//
//go:embed canonical/*.lp conventions/*.lp engine/*.lp
var Files embed.FS
