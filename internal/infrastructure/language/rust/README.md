# Rust facts

The adapter uses the pinned pure-Go tree-sitter Rust grammar (`gotreesitter`)
and Cargo workspace/module resolution (`Cargo.toml`, `mod` declarations,
`use` trees, `pub use` re-exports, `extern crate`, and unshadowed
root-qualified inline paths). Neither `cargo` nor `rustc` is invoked at
runtime. Request `resolved_calls` or `field_types` through `Producer.Facts`;
import-only checks retain the parallel scan path without building the
cross-file resolution index.

Production facts omit items annotated with `#[cfg(test)]` (other than
`#[cfg(not(test))]`) and `#![cfg(test)]` modules so unit tests co-located inside
production `.rs` files never trigger production rule findings. `DeclaredTests`
walks all modules including `#[cfg(test)]` and is stripped from `FactsFor` and
extensions so only `verified_by` checks read inline tests.

Fields cover named structs and tuple structs (`"0"`, `"1"`, ...). Trait
declarations emit `interface` and member `method`s; `impl` blocks attach
inherent and trait-impl `method`s to their target type (`Trait` impl methods
count as exported). Type and call resolution follows references, pointers,
smart pointers (`Box`, `Rc`, `Arc`), `Option`, `Result<T, E>` results,
collection `Holds` elements (`Vec`, `HashMap`, `BTreeMap`, `HashSet`, etc.),
repository `type` aliases, generic trait bounds (`<R: Trait>` / `where`), and
local `let` bindings. Unbound type parameters, macro-generated items/calls, and
unresolvable dynamic expressions remain `undetermined` with explicit reasons.
