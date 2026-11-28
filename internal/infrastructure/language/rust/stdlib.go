package rust

// rustStdlibRoots are the built-in Rust standard crates available without
// a Cargo.toml dependency entry.
var rustStdlibRoots = map[string]bool{
	"std":        true,
	"core":       true,
	"alloc":      true,
	"proc_macro": true,
	kwTest:       true,
}

// isStdlibRoot reports whether a crate root name belongs to the Rust
// standard library.
func isStdlibRoot(ident string) bool {
	return rustStdlibRoots[ident]
}
