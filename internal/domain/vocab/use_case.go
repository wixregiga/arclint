package vocab

type UseCase struct {
	Name       string
	Definition string
	Aliases    []string
	Line       int
}

func (u UseCase) validate() error {
	return requireDefinition(u.Line, "use case", u.Name, u.Definition)
}

func (u UseCase) clone() UseCase {
	out := u
	out.Aliases = cloneStrings(u.Aliases)
	return out
}
