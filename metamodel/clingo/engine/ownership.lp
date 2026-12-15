% Clingo's ground atoms lose their file of origin. Ask its own AST for every
% predicate referenced in canonical code, including rules with inactive bodies.
#script (python)
import clingo.ast

def signatures(path):
    found = set()
    class References(clingo.ast.Transformer):
        def visit_SymbolicAtom(self, atom):
            term = atom.symbol
            found.add((term.name, len(term.arguments)))
            self.visit_children(atom)
            return atom
        def visit_SymbolicTerm(self, term):
            if str(term) in ("convention", "policy_adopted", "actor_initiated", "goal_outcome"):
                found.add((str(term), 0))
            return term
    clingo.ast.parse_files([path.string], References().visit)
    return [clingo.Tuple_([clingo.String(name), clingo.Number(n)]) for name,n in sorted(found)]
#end.
canonical_use(F,@signatures(F)) :- canonical_file(F).
