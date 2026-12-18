package clingoprogram

import "embed"

//go:embed canonical/*.lp conventions/*.lp engine/*.lp
var Files embed.FS
