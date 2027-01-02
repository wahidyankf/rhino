package cli

import (
	"fmt"

	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// Request is one parsed invocation and what it runs against.
type Request struct {
	Invocation *Invocation
	// Tree is the repository the invocation names: the one it started in, or
	// the one `--root` selects.
	Tree  repositoryapp.Tree
	Stdin *string
}

// Route runs one command.
type Route func(Request) Outcome

// Routes maps each command category to the route that runs it.
type Routes map[string]Route

// Dispatch parses args and runs the route of the command they name. tree is the
// repository the invocation starts in.
func Dispatch(tree repositoryapp.Tree, args []string, stdin *string, routes Routes) Outcome {
	parsed, refusal := Parse(args)
	if refusal != nil {
		return Refused(Body(refusal.Format, refusal.Code, refusal.Message))
	}
	if parsed.Help != nil {
		return Clean(parsed.Help.Text)
	}
	invocation := parsed.Run

	current := tree
	if invocation.Root != nil {
		rerooted, err := tree.RootedAt(*invocation.Root)
		if err != nil {
			return RefuseWith(invocation.Format, repository.RepositoryUnusable, err.Error())
		}
		current = rerooted
	}

	route, found := routes[invocation.Category]
	if !found {
		// Parse takes every category from its leaf table, and the composition
		// root routes each of those, so this is a broken invariant.
		panic("unrouted command category `" + invocation.Category + "`")
	}
	return route(Request{Invocation: invocation, Tree: current, Stdin: stdin})
}

// VersionRoute reports the release identity of a build.
func VersionRoute(version, commit string) Route {
	return func(request Request) Outcome {
		if request.Invocation.Format == JSON {
			return Clean(fmt.Sprintf("{\"schemaVersion\":1,\"version\":%s,\"commit\":%s}\n",
				repository.Quote(version), repository.Quote(commit)))
		}
		return Clean(version + "\n")
	}
}
