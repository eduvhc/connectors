package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

func (s *Store) UpsertPeople(ctx context.Context, people []client.Person) error {
	if len(people) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, person := range people {
		person.MRI = strings.TrimSpace(person.MRI)
		if person.MRI == "" {
			continue
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO people
			(mri, name, email, job_title, department, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(mri) DO UPDATE SET
			 name=CASE WHEN excluded.name <> '' THEN excluded.name ELSE people.name END,
			 email=CASE WHEN excluded.email <> '' THEN excluded.email ELSE people.email END,
			 job_title=CASE WHEN excluded.job_title <> '' THEN excluded.job_title ELSE people.job_title END,
			 department=CASE WHEN excluded.department <> '' THEN excluded.department ELSE people.department END,
			 updated_at=excluded.updated_at`,
			person.MRI, person.Name, person.Email, person.JobTitle, person.Department, now)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) People(ctx context.Context, query string) ([]client.Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	statement := `SELECT mri, name, email, job_title, department FROM people`
	args := []any{}
	if strings.HasPrefix(query, "8:") {
		statement += " WHERE mri = ?"
		args = append(args, query)
	} else {
		statement += ` WHERE mri = ? OR email = ? COLLATE NOCASE OR name LIKE ? ESCAPE '\'`
		args = append(args, query, query, escapeLike(query)+"%")
	}
	statement += " ORDER BY name COLLATE NOCASE ASC, email COLLATE NOCASE ASC, mri ASC LIMIT ?"
	args = append(args, maxPeopleResults)
	rows, err := s.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := make([]client.Person, 0)
	for rows.Next() {
		var person client.Person
		if err := rows.Scan(&person.MRI, &person.Name, &person.Email, &person.JobTitle, &person.Department); err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}
