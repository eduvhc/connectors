package client

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

func MatchPerson(query string, candidates []Person) (Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Person{}, errors.New("people query is required")
	}
	if len(candidates) == 0 {
		return Person{}, fmt.Errorf("%w: %s", ErrPersonNotFound, query)
	}
	var exact []Person
	for _, candidate := range candidates {
		if strings.EqualFold(strings.TrimSpace(candidate.Name), query) || strings.EqualFold(candidate.Email, query) {
			exact = append(exact, candidate)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return Person{}, &AmbiguousPersonError{Query: query, Candidates: exact}
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	return Person{}, &AmbiguousPersonError{Query: query, Candidates: candidates}
}

func (c *Client) ResolvePerson(ctx context.Context, query string) (Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Person{}, errors.New("people query is required")
	}
	if strings.HasPrefix(query, "8:") {
		if strings.HasPrefix(query, orgIDPrefix) {
			person, err := c.lookupUser(ctx, strings.TrimPrefix(query, orgIDPrefix))
			if err == nil && person != nil {
				return *person, nil
			}
		}
		return Person{MRI: query}, nil
	}
	candidates, err := c.SearchPeople(ctx, query)
	if err != nil {
		return Person{}, err
	}
	return MatchPerson(query, candidates)
}
