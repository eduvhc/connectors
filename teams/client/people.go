package client

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

var ErrPersonNotFound = errors.New("person not found")

type Person struct {
	MRI        string `json:"mri"`
	Name       string `json:"name"`
	Email      string `json:"email,omitempty"`
	JobTitle   string `json:"jobTitle,omitempty"`
	Department string `json:"department,omitempty"`
}

type AmbiguousPersonError struct {
	Query      string
	Candidates []Person
}

func (e *AmbiguousPersonError) Error() string {
	return fmt.Sprintf("more than one person matches %q", e.Query)
}

type graphUser struct {
	ID                string `json:"id"`
	DisplayName       string `json:"displayName"`
	Mail              string `json:"mail"`
	UserPrincipalName string `json:"userPrincipalName"`
	JobTitle          string `json:"jobTitle"`
	Department        string `json:"department"`
}

func personFromGraph(user graphUser) Person {
	email := user.Mail
	if email == "" {
		email = user.UserPrincipalName
	}
	return Person{
		MRI:        "8:orgid:" + user.ID,
		Name:       user.DisplayName,
		Email:      email,
		JobTitle:   user.JobTitle,
		Department: user.Department,
	}
}

func escapeOData(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func (c *Client) lookupUser(ctx context.Context, id string) (*Person, error) {
	target := c.session.cfg.GraphBase + "/users/" + url.PathEscape(id) + "?" + querySelect + "=" + graphPeopleSelect
	body, err := c.session.graphGet(ctx, target)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == 404 {
			return nil, nil
		}
		return nil, err
	}
	var user graphUser
	if err := decodeResponse(body, &user, "person"); err != nil {
		return nil, err
	}
	if user.ID == "" {
		return nil, nil
	}
	person := personFromGraph(user)
	return &person, nil
}

func sortPeople(people []Person) {
	slices.SortFunc(people, func(a, b Person) int {
		left := strings.ToLower(a.Name + "\x00" + a.Email)
		right := strings.ToLower(b.Name + "\x00" + b.Email)
		if left != right {
			return strings.Compare(left, right)
		}
		return strings.Compare(a.MRI, b.MRI)
	})
}

func (c *Client) SearchPeople(ctx context.Context, query string) ([]Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("people query is required")
	}
	if strings.HasPrefix(query, "8:orgid:") {
		person, err := c.lookupUser(ctx, strings.TrimPrefix(query, "8:orgid:"))
		if err != nil {
			return nil, err
		}
		if person != nil {
			return []Person{*person}, nil
		}
		return []Person{{MRI: query}}, nil
	}
	if strings.Contains(query, "@") {
		person, err := c.lookupUser(ctx, query)
		if err != nil {
			return nil, err
		}
		if person != nil {
			return []Person{*person}, nil
		}
	}
	filter := fmt.Sprintf("startswith(displayName,'%s')", escapeOData(query))
	target := c.session.cfg.GraphBase + "/users?$top=25&" + querySelect + "=" + graphPeopleSelect + "&$filter=" + url.QueryEscape(filter)
	body, err := c.session.graphGet(ctx, target)
	if err != nil {
		return nil, err
	}
	var page graphPage[graphUser]
	if err := decodeResponse(body, &page, "people"); err != nil {
		return nil, err
	}
	seen := map[string]struct{}{}
	people := make([]Person, 0, len(page.Value))
	for _, user := range page.Value {
		person := personFromGraph(user)
		if person.MRI == "8:orgid:" || person.Name == "" {
			continue
		}
		if _, exists := seen[person.MRI]; exists {
			continue
		}
		seen[person.MRI] = struct{}{}
		people = append(people, person)
	}
	sortPeople(people)
	return people, nil
}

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
		if strings.HasPrefix(query, "8:orgid:") {
			person, err := c.lookupUser(ctx, strings.TrimPrefix(query, "8:orgid:"))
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
