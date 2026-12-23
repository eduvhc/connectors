package mcp

import (
	"context"
	"strings"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type peopleInput struct {
	Query string `json:"query" jsonschema:"name or email to search for"`
}

type peopleOutput struct {
	People    []client.Person `json:"people"`
	Truncated bool            `json:"truncated,omitempty"`
	Hint      string          `json:"hint,omitempty"`
}

func (t *toolset) people(ctx context.Context, input peopleInput) (peopleOutput, error) {
	query := strings.TrimSpace(input.Query)
	if query == "" {
		return peopleOutput{}, mcpserver.Faultf("query is required; pass a name or email")
	}
	cfg := t.config()
	people, err := app.NewService(t.backend(cfg), nil).People(ctx, query, app.ReadOptions{})
	if err != nil {
		return peopleOutput{}, err
	}
	truncated := false
	hint := ""
	if len(people) > maxPeople {
		people = people[:maxPeople]
		truncated = true
		hint = "refine the query to see fewer people"
	}
	items := append([]client.Person(nil), people...)
	return fitResult(items, func(items []client.Person, truncated bool, hint string) peopleOutput {
		if items == nil {
			items = make([]client.Person, 0)
		}
		return peopleOutput{People: items, Truncated: truncated, Hint: hint}
	}, truncated, hint, "refine the query to see fewer people", false), nil
}
