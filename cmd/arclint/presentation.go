package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/wixregiga/arclint/internal/delivery/cli"
)

// Process-level presentation values. human is the default when --format
// is absent; json forces the JSON renderer regardless of color or TTY.
const (
	presentationFormatHuman = "human"
	presentationFormatJSON  = "json"
	domainCommandName       = "domain"
	flagFormat              = "--format"
	flagNoColor             = "--no-color"
)

// resolvePresentation peels process-level --format and --no-color from
// raw argv (split and equal forms), then selects the Renderer identity.
//
// Selection:
//   - json → RendererJSON (wins over color/TTY)
//   - human + color enabled + stdout TTY → RendererLipgloss
//   - otherwise → RendererPlain
//
// Color is disabled by --no-color or a non-empty NO_COLOR env value.
// Shell completion invocations leave argv untouched and select plain so
// Cobra root flag completion still sees --format.
func resolvePresentation(args []string, noColorEnv string, stdoutIsTTY bool) (cli.RendererName, []string, error) {
	if isCompletionInvocation(args) {
		return cli.RendererPlain, args, nil
	}
	if isDomainWorkbenchInvocation(args) {
		norm, err := normalizeDomainWorkbenchArgs(args)
		if err != nil {
			return "", nil, err
		}
		return cli.RendererPlain, norm, nil
	}

	format := presentationFormatHuman
	noColor := false
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		switch {
		case a == flagFormat:
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("--format requires a value")
			}
			i++
			format = args[i]
		case strings.HasPrefix(a, flagFormat+"="):
			format = strings.TrimPrefix(a, flagFormat+"=")
		case a == flagNoColor:
			noColor = true
		case strings.HasPrefix(a, flagNoColor+"="):
			parsed, err := parseNoColorEqual(strings.TrimPrefix(a, flagNoColor+"="))
			if err != nil {
				return "", nil, err
			}
			noColor = parsed
		default:
			rest = append(rest, a)
		}
	}

	switch format {
	case presentationFormatHuman, presentationFormatJSON:
	default:
		return "", nil, fmt.Errorf("unknown format %q (human, json)", format)
	}

	if format == presentationFormatJSON {
		return cli.RendererJSON, rest, nil
	}
	if colorEnabled(noColor, noColorEnv) && stdoutIsTTY {
		return cli.RendererLipgloss, rest, nil
	}
	return cli.RendererPlain, rest, nil
}

// parseNoColorEqual interprets the equal-form value of --no-color with
// the same accepted tokens as a Cobra bool flag (strconv.ParseBool).
func parseNoColorEqual(v string) (bool, error) {
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("invalid value %q for --no-color: %w", v, err)
	}
	return parsed, nil
}

func colorEnabled(noColorFlag bool, noColorEnv string) bool {
	return !noColorFlag && noColorEnv == ""
}

// isCompletionInvocation reports whether argv is a shell-completion
// request. Those keep process flags so the root descriptors can complete.
func isCompletionInvocation(args []string) bool {
	switch firstPositional(args) {
	case "__complete", "__completeNoDesc", "completion":
		return true
	default:
		return false
	}
}

func domainSubcommand(args []string) (string, []string, bool) {
	skipNext := false
	seenDomain := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return "", nil, false
		}
		switch {
		case skipNext:
			skipNext = false
		case !seenDomain && a == flagFormat:
			skipNext = true
		case !seenDomain && (strings.HasPrefix(a, flagFormat+"=") || a == flagNoColor || strings.HasPrefix(a, flagNoColor+"=")):
		case strings.HasPrefix(a, "-"):
		case !seenDomain:
			if a != domainCommandName {
				return "", nil, false
			}
			seenDomain = true
		default:
			return a, args[i+1:], true
		}
	}
	return "", nil, false
}

func isDomainWorkbenchInvocation(args []string) bool {
	sub, rest, ok := domainSubcommand(args)
	if !ok {
		return false
	}
	switch sub {
	case "discover", "evaluate", "classify":
		return true
	case "schema":
		for _, a := range rest {
			if a == "--" {
				break
			}
			if a == "--classifier" || a == "--classifier=true" || a == "--concepts" || strings.HasPrefix(a, "--concepts=") {
				return true
			}
		}
		return false
	case "define":
		for _, a := range rest {
			if a == "--" {
				break
			}
			if a == "-" || a == "--apply" || a == "--apply=true" || a == "--dry-run" || a == "--dry-run=true" ||
				a == "--expected-revision" || strings.HasPrefix(a, "--expected-revision=") ||
				a == "--digest" || strings.HasPrefix(a, "--digest=") {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func normalizeDomainWorkbenchArgs(args []string) ([]string, error) {
	var rest []string
	var leadFmt string
	seenDomain, hasSubFmt := false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		switch {
		case a == flagNoColor:
		case strings.HasPrefix(a, flagNoColor+"="):
			if _, err := parseNoColorEqual(strings.TrimPrefix(a, flagNoColor+"=")); err != nil {
				return nil, err
			}
		case !seenDomain && a == flagFormat:
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--format requires a value")
			}
			i++
			leadFmt = args[i]
		case !seenDomain && strings.HasPrefix(a, flagFormat+"="):
			leadFmt = strings.TrimPrefix(a, flagFormat+"=")
		default:
			seenDomain = seenDomain || a == domainCommandName
			hasSubFmt = hasSubFmt || (seenDomain && (a == flagFormat || strings.HasPrefix(a, flagFormat+"=")))
			rest = append(rest, a)
		}
	}
	if leadFmt != "" && !hasSubFmt && len(rest) >= 1 {
		insertAt := 1
		if len(rest) >= 2 && rest[1] != "--" {
			insertAt = 2
		}
		return append(append(append([]string(nil), rest[:insertAt]...), flagFormat, leadFmt), rest[insertAt:]...), nil
	}
	return rest, nil
}
