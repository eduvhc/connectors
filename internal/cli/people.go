package cli

import (
	"context"
	"fmt"
	"strings"

	teams "github.com/eduvhc/tms/teams"
)

func (a *App) printPeopleCandidates(query string, candidates []teams.Person) {
	fmt.Fprintf(a.err, "More than one person matches %q:\n", query)
	for _, person := range candidates {
		details := strings.TrimSpace(person.JobTitle)
		if details != "" && person.Department != "" {
			details += ", " + person.Department
		} else if details == "" {
			details = person.Department
		}
		line := fmt.Sprintf("  %s", person.Name)
		if person.Email != "" {
			line += " <" + person.Email + ">"
		}
		if details != "" {
			line += " (" + details + ")"
		}
		if person.MRI != "" {
			line += "  " + person.MRI
		}
		fmt.Fprintln(a.err, line)
	}
	fmt.Fprintln(a.err, "Use an email or MRI with --from.")
}

func (a *App) peopleCommand(ctx context.Context, args []string) int {
	if len(args) == 0 || args[0] != "find" {
		fmt.Fprintln(a.err, "usage: tms people find <query> [--json]")
		return 2
	}
	fs, asJSON := a.newFlags("people find")
	if fs.Parse(reorderFlags(args[1:], nil)) != nil {
		return 2
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		fmt.Fprintln(a.err, "usage: tms people find <query> [--json]")
		return 2
	}
	people, err := a.client(teams.DefaultConfig()).SearchPeople(ctx, query)
	if err != nil {
		return a.readError(err)
	}
	if *asJSON {
		a.writeJSON(people)
		return 0
	}
	if len(people) == 0 {
		fmt.Fprintln(a.out, "No people found.")
		return 0
	}
	for _, person := range people {
		line := person.Name
		if person.Email != "" {
			line += " <" + person.Email + ">"
		}
		if person.JobTitle != "" {
			line += " — " + person.JobTitle
		}
		if person.MRI != "" {
			line += "  " + person.MRI
		}
		fmt.Fprintln(a.out, line)
	}
	return 0
}
