package conformance

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/rule"
)

// locateUseCases finds every recorded use case of the domain in every
// observed file, after each context's model is located: a use case is
// an operation of the application layer, and nothing says where that
// layer lives. A use case's location never joins its context's code.
// Only the checks that judge a use case's code call it, and it reads
// every declaration once for all use cases.
func (code *domainCode) locateUseCases() {
	var names []string
	for _, cc := range code.contexts {
		for _, u := range cc.ctx.UseCases {
			names = append(names, u.Name)
		}
	}
	if len(names) == 0 {
		return
	}
	found := code.all.useCaseDecls(names, code.modelOwners())
	for i := range code.contexts {
		cc := &code.contexts[i]
		cc.useCases = make(map[string]termLocation, len(cc.ctx.UseCases))
		for _, u := range cc.ctx.UseCases {
			cc.useCases[u.Name] = termLocation{candidates: found[u.Name]}
		}
	}
}

// ownerKey names the type a member belongs to: its package in Go and
// Rust, its file elsewhere, with the type's name.
type ownerKey struct {
	lang      rule.Language
	unit, pkg string
	name      string
}

func typeKeyOf(f fileFacts, name string) ownerKey {
	if f.lang == rule.LanguageGo || f.lang == rule.LanguageRust {
		return ownerKey{lang: f.lang, unit: path.Dir(f.path), pkg: f.pkg, name: name}
	}
	return ownerKey{lang: f.lang, unit: f.path, name: name}
}

// modelOwners lists the types of every located recorded model term
// across the domain: aggregate roots and every other located term.
func (code domainCode) modelOwners() map[ownerKey]bool {
	out := map[ownerKey]bool{}
	for _, r := range code.roots {
		out[typeKeyOf(r.root.file, r.root.decl.Name)] = true
	}
	for _, cc := range code.contexts {
		for _, loc := range cc.terms {
			if loc.located() {
				out[typeKeyOf(loc.decl().file, loc.decl().decl.Name)] = true
			}
		}
	}
	return out
}

// useCaseDecls lists, for each use case name, the declarations that
// spell it: a function, a method of a type that is neither a recorded
// model term nor an interface, or a type that carries behaviour and
// declares methods. A recorded model term itself and every declaration
// of a test file are never candidates.
func (idx contractIndex) useCaseDecls(names []string, model map[ownerKey]bool) map[string][]locDecl {
	interfaces, withMethods := map[ownerKey]bool{}, map[ownerKey]bool{}
	for _, f := range idx.files {
		for _, d := range f.decls {
			switch {
			case d.Kind == declKindInterface:
				interfaces[typeKeyOf(f, d.Name)] = true
			case d.Kind == declKindMethod && d.Owner != "":
				withMethods[typeKeyOf(f, d.Owner)] = true
			}
		}
	}
	out := map[string][]locDecl{}
	for _, f := range idx.files {
		if isTestFile(f.path) {
			continue
		}
		for _, d := range f.decls {
			var spells func(name string) bool
			switch {
			case d.Kind == declKindFunc:
				spells = func(name string) bool { return spellsOperation(f, d.Name, name) }
			case d.Kind == declKindMethod:
				if owner := typeKeyOf(f, d.Owner); model[owner] || interfaces[owner] {
					continue
				}
				spells = func(name string) bool { return spellsOperation(f, d.Name, name) }
			case isTypeKind(d.Kind):
				ld := locDecl{file: f, decl: d}
				if self := typeKeyOf(f, d.Name); model[self] || !withMethods[self] || !carriesBehaviour(ld) {
					continue
				}
				spells = func(name string) bool { return f.spellsType(d.Name, name) }
			default:
				continue
			}
			for _, name := range names {
				if spells(name) {
					out[name] = append(out[name], locDecl{file: f, decl: d})
				}
			}
		}
	}
	return out
}

// spellsOperation reports a function or method name that spells a use
// case: the recorded spelling, or the name in the file's method case.
func spellsOperation(f fileFacts, declared, name string) bool {
	return declared == name || methodSpelled(declared, name, f.lang)
}

// useCaseUnit is the unit a located use case is declared in: its
// package directory in Go and Rust, its file in TypeScript and Python.
func useCaseUnit(d locDecl) string {
	if d.file.lang == rule.LanguageGo || d.file.lang == rule.LanguageRust {
		return path.Dir(d.file.path)
	}
	return d.file.path
}

// runs reports a call made inside a located use case: inside the
// function, inside the method, or inside any method of the type.
func runs(uc locDecl, f fileFacts, c Call) bool {
	switch uc.decl.Kind {
	case declKindFunc:
		return c.EnclosingOwner == "" && c.Enclosing == uc.decl.Name && f.path == uc.file.path
	case declKindMethod:
		return c.Enclosing == uc.decl.Name && c.EnclosingOwner == uc.decl.Owner && f.path == uc.file.path
	default:
		return uc.owns(f, c.EnclosingOwner)
	}
}

// useCaseCalls lists the calls a located use case makes, with every
// reference resolution could not follow and every file whose calls are
// not available.
func useCaseCalls(all contractIndex, uc locDecl) ([]Call, []string) {
	var calls []Call
	var unresolved []string
	unit := all.within(path.Dir(uc.file.path))
	for _, g := range unit.sourceGaps() {
		unresolved = append(unresolved, g.path+": "+g.reason)
	}
	for _, f := range unit.files {
		operation := uc.decl.Kind == declKindFunc || uc.decl.Kind == declKindMethod
		if isTestFile(f.path) || operation && f.path != uc.file.path {
			continue
		}
		if !f.resolvedCalls {
			unresolved = append(unresolved, f.path+": its resolved calls are not available")
			continue
		}
		for _, c := range f.calls {
			if !runs(uc, f, c) {
				continue
			}
			calls = append(calls, c)
			what := fmt.Sprintf("call %s in %s", c.Callee, operationName(c))
			if c.Target.Resolution == ResolutionUndetermined {
				unresolved = append(unresolved, unresolvedAt(f.path, c.Line, what, c.Target))
			} else if c.Receiver.Resolution == ResolutionUndetermined {
				unresolved = append(unresolved, unresolvedAt(f.path, c.Line, what, c.Receiver))
			}
		}
	}
	return calls, unresolved
}

// operationName spells the function or method a call is made in.
func operationName(c Call) string {
	if c.EnclosingOwner == "" {
		return c.Enclosing
	}
	return c.EnclosingOwner + "." + c.Enclosing
}

// declName spells a located declaration as code names it.
func declName(d locDecl) string {
	if d.decl.Kind == declKindMethod {
		return d.decl.Owner + "." + d.decl.Name
	}
	return d.decl.Name
}

// repeatedFlag spells a repeatable flag once per value.
func repeatedFlag(flag string, values []string) string {
	var b strings.Builder
	for _, v := range values {
		b.WriteString(" " + flag + " " + v)
	}
	return b.String()
}

// reaches reports a call that runs an operation of a declared type:
// through the method it calls or the value it calls it on. A call whose
// target is the type itself, a Go conversion, runs none of them.
func reaches(c Call, d locDecl) bool {
	return c.Target.Owner != "" && d.declaredBy(c.Target) || d.declaredBy(c.Receiver)
}

// checkUseCaseDeclared judges usecase/declared.
func checkUseCaseDeclared(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, u := range cc.ctx.UseCases {
		loc := cc.useCases[u.Name]
		if loc.located() {
			continue
		}
		file, line := cc.recordAnchor(u.Line)
		message := fmt.Sprintf("use case %s of context %s names no function, method, or type declaration in the repository", u.Name, cc.ctx.Name)
		remedy := fmt.Sprintf("declare the operation that runs %s: a function or method named %s, or a type named %s whose methods run it", u.Name, u.Name, u.Name)
		if loc.ambiguous() {
			message = fmt.Sprintf("use case %s of context %s is declared %d times in the repository (%s), and nothing tells which runs it", u.Name, cc.ctx.Name, len(loc.candidates), candidateList(loc.candidates))
			remedy = fmt.Sprintf("rename every declaration but the one that runs %s, or exclude the others under scan.exclude in %s", u.Name, rule.RulesetFileName)
		}
		v, err := newViolation(r, subject, file, line, message, remedy)
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// checkUseCaseChangesOneAggregate judges usecase/changes-one-aggregate.
func checkUseCaseChangesOneAggregate(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, u := range cc.ctx.UseCases {
		if len(u.Changes) < 2 {
			continue
		}
		file, line := cc.recordAnchor(u.Line)
		v, err := newViolation(r, subject, file, line,
			fmt.Sprintf("use case %s of context %s changes %d aggregates (%s); one transaction changes one aggregate", u.Name, cc.ctx.Name, len(u.Changes), strings.Join(u.Changes, ", ")),
			fmt.Sprintf("ask whether the rule that joins %s must hold at every instant: if not, change one aggregate in %s and bring the others up to date in use cases of their own; if it must, it is one aggregate's invariant", strings.Join(u.Changes, " and "), u.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// checkUseCaseLoadedAggregatesHaveRepositories judges
// usecase/loaded-aggregates-have-repositories.
func checkUseCaseLoadedAggregatesHaveRepositories(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, u := range cc.ctx.UseCases {
		for _, l := range []struct {
			verb  string
			names []string
		}{{"changes", u.Changes}, {"reads", u.Reads}} {
			for _, name := range l.names {
				agg, ok := cc.ctx.Aggregate(name)
				if !ok || agg.Repository != "" {
					continue
				}
				file, line := cc.recordAnchor(u.Line)
				v, err := newViolation(r, subject, file, line,
					fmt.Sprintf("use case %s of context %s %s %s, which records no repository", u.Name, cc.ctx.Name, l.verb, name),
					fmt.Sprintf("record the repository of %s: arclint domain define aggregate %s --repository <name> --context %s", name, name, cc.ctx.Name))
				if err != nil {
					return nil, err
				}
				vs = append(vs, v)
			}
		}
	}
	return vs, nil
}

// recordedRepository is one located repository with the aggregate and
// context it serves.
type recordedRepository struct {
	context, aggregate string
	decl               locDecl
}

// locatedRepositories lists every located repository of the domain,
// with what a repository spelled twice leaves undetermined.
func (code domainCode) locatedRepositories() ([]recordedRepository, []string) {
	var repos []recordedRepository
	var unresolved []string
	for _, cc := range code.contexts {
		for _, agg := range cc.ctx.Aggregates {
			if agg.Repository == "" {
				continue
			}
			loc := cc.terms[agg.Repository]
			switch {
			case loc.located():
				repos = append(repos, recordedRepository{context: cc.ctx.Name, aggregate: agg.Name, decl: loc.decl()})
			case loc.ambiguous():
				unresolved = append(unresolved, fmt.Sprintf("repository %s is spelled by %s, so a use case holding it cannot be recognized", agg.Repository, candidateList(loc.candidates)))
			}
		}
	}
	return repos, unresolved
}

// servedBy lists every located repository a reference names: one
// entry for each aggregate the declaration serves.
func servedBy(repos []recordedRepository, ref Reference) []recordedRepository {
	var out []recordedRepository
	for _, repo := range repos {
		if repo.decl.declaredBy(ref) {
			out = append(out, repo)
		}
	}
	return out
}

// checkUseCaseListsEveryAggregateItUses judges
// usecase/lists-every-aggregate-it-uses: a type by every repository its
// fields hold, a function or method by every repository it calls. A
// repository that serves several aggregates is a repository of each.
func checkUseCaseListsEveryAggregateItUses(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, []string, error) {
	repos, unresolved := code.locatedRepositories()
	if len(repos) == 0 {
		return nil, unresolved, nil
	}
	var vs []Violation
	for _, u := range cc.ctx.UseCases {
		loc := cc.useCases[u.Name]
		if !loc.located() {
			continue
		}
		uc := loc.decl()
		unlisted := func(found []recordedRepository) []recordedRepository {
			var out []recordedRepository
			for _, repo := range found {
				if repo.context != cc.ctx.Name || !slices.Contains(u.Uses(), repo.aggregate) {
					out = append(out, repo)
				}
			}
			return out
		}
		report := func(file string, line int, holding, what string, repo recordedRepository) error {
			remedy := fmt.Sprintf("remove %s, or record %s under the reads of %s: arclint domain define usecase %s%s --context %s", holding, repo.aggregate, u.Name, u.Name, repeatedFlag("--reads", append(slices.Clone(u.Reads), repo.aggregate)), cc.ctx.Name)
			if repo.context != cc.ctx.Name {
				remedy = fmt.Sprintf("remove %s: %s is an aggregate of context %s, and a use case of context %s changes and reads only its own aggregates", holding, repo.aggregate, repo.context, cc.ctx.Name)
			}
			v, err := newViolation(r, subject, file, line,
				fmt.Sprintf("use case %s: %s %s, the repository of %s, which the use case lists under neither changes nor reads", u.Name, what, repo.decl.decl.Name, repo.aggregate),
				remedy)
			if err != nil {
				return err
			}
			vs = append(vs, v)
			return nil
		}
		if uc.decl.Kind != declKindFunc && uc.decl.Kind != declKindMethod {
			fields, gaps := code.all.within(path.Dir(uc.file.path)).resolvedFields()
			unresolved = append(unresolved, gapsAt(gaps, func(fileGap) bool { return true })...)
			for _, field := range fields {
				if !uc.owns(field.file, field.decl.Owner) {
					continue
				}
				for _, ref := range field.decl.Holds {
					if ref.Resolution == ResolutionUndetermined {
						unresolved = append(unresolved, unresolvedAt(field.file.path, field.decl.StartLine, fieldWhat(field)+" of use case "+u.Name, ref))
						continue
					}
					for _, repo := range unlisted(servedBy(repos, ref)) {
						if err := report(field.file.path, field.decl.StartLine, "the field", fieldWhat(field)+" holds", repo); err != nil {
							return nil, nil, err
						}
					}
				}
			}
			continue
		}
		calls, open := useCaseCalls(code.all, uc)
		unresolved = append(unresolved, open...)
		for _, c := range calls {
			found := servedBy(repos, c.Receiver)
			if c.Target.Owner != "" {
				for _, repo := range servedBy(repos, c.Target) {
					if !slices.ContainsFunc(found, func(f recordedRepository) bool { return f.aggregate == repo.aggregate && f.context == repo.context }) {
						found = append(found, repo)
					}
				}
			}
			for _, repo := range unlisted(found) {
				if err := report(uc.file.path, c.Line, "the call", declName(uc)+" calls "+c.Callee+" of", repo); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	return vs, unresolved, nil
}

// checkUseCaseCallsItsDomainService judges usecase/calls-its-domain-service.
func checkUseCaseCallsItsDomainService(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, []string, error) {
	var vs []Violation
	var unresolved []string
	for _, u := range cc.ctx.UseCases {
		loc := cc.useCases[u.Name]
		if u.DecidedBy == "" || !loc.located() {
			continue
		}
		svc := cc.terms[u.DecidedBy]
		if svc.ambiguous() {
			unresolved = append(unresolved, fmt.Sprintf("domain service %s is spelled by %s, so a call reaching it cannot be recognized", u.DecidedBy, candidateList(svc.candidates)))
			continue
		}
		if !svc.located() {
			continue
		}
		uc := loc.decl()
		calls, open := useCaseCalls(code.all, uc)
		if slices.ContainsFunc(calls, func(c Call) bool { return reaches(c, svc.decl()) }) {
			continue
		}
		if len(open) > 0 {
			unresolved = append(unresolved, open...)
			continue
		}
		v, err := newViolation(r, subject, uc.file.path, uc.decl.StartLine,
			fmt.Sprintf("use case %s is decided by %s, but %s calls no operation of %s", u.Name, u.DecidedBy, declName(uc), u.DecidedBy),
			fmt.Sprintf("call the operation of %s that decides for %s, or record the domain service that does: arclint domain define usecase %s --decided-by <service> --context %s", u.DecidedBy, u.Name, u.Name, cc.ctx.Name))
		if err != nil {
			return nil, nil, err
		}
		vs = append(vs, v)
	}
	return vs, unresolved, nil
}

// useCaseUnits lists the units of every located use case of the
// domain, each with the use cases it declares, and what an ambiguous
// use case leaves open: the units of all its candidates.
func (code domainCode) useCaseUnits() (located, ambiguous map[string][]string) {
	located, ambiguous = map[string][]string{}, map[string][]string{}
	for _, cc := range code.contexts {
		for _, u := range cc.ctx.UseCases {
			loc := cc.useCases[u.Name]
			switch {
			case loc.located():
				unit := useCaseUnit(loc.decl())
				located[unit] = append(located[unit], u.Name)
			case loc.ambiguous():
				for _, d := range loc.candidates {
					unit := useCaseUnit(d)
					ambiguous[unit] = append(ambiguous[unit], u.Name)
				}
			}
		}
	}
	return located, ambiguous
}

// inUnit reports whether a file is of a unit: the unit itself, or a
// file of the unit's directory.
func inUnit(file, unit string) bool {
	return file == unit || path.Dir(file) == unit
}

// importedUnit finds the unit among units an import lands in: the
// target file, the directory of the target file, or the target
// directory.
func importedUnit(imp Import, units map[string][]string) (string, bool) {
	var hits []string
	for unit := range units {
		if imp.TargetFile != "" && (imp.TargetFile == unit || path.Dir(imp.TargetFile) == unit) ||
			imp.TargetFile == "" && imp.TargetDir == unit {
			hits = append(hits, unit)
		}
	}
	if len(hits) == 0 {
		return "", false
	}
	sort.Strings(hits)
	return hits[0], true
}

// checkModelImportsNoUseCase judges domain_isolation/model-imports-no-usecase:
// the context's code, less the files of every unit that declares a use
// case, imports none of those units.
func checkModelImportsNoUseCase(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, []string, error) {
	located, ambiguous := code.useCaseUnits()
	inAny := func(file string, units map[string][]string) bool {
		for unit := range units {
			if inUnit(file, unit) {
				return true
			}
		}
		return false
	}
	var vs []Violation
	var unresolved []string
	for _, fi := range cc.imports {
		if inAny(fi.path, located) {
			continue
		}
		if unit, ok := importedUnit(fi.imp, located); ok {
			names := located[unit]
			v, err := newViolation(r, subject, fi.path, fi.imp.Line,
				fmt.Sprintf("the model of context %s imports %s, which declares the use case %s", cc.ctx.Name, unit, strings.Join(names, ", ")),
				fmt.Sprintf("remove the import: the use case calls the model, and the model never calls %s", strings.Join(names, ", ")))
			if err != nil {
				return nil, nil, err
			}
			vs = append(vs, v)
			continue
		}
		if unit, ok := importedUnit(fi.imp, ambiguous); ok && !inAny(fi.path, ambiguous) {
			unresolved = append(unresolved, fmt.Sprintf("%s:%d imports %s, which declares a candidate for the use case %s, spelled more than once", fi.path, fi.imp.Line, unit, strings.Join(ambiguous[unit], ", ")))
		}
	}
	return vs, unresolved, nil
}
