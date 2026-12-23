package sqlite

import (
	"context"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

func TestPeopleUpsertQueryAndMerge(t *testing.T) {
	store, _ := openTestStore(t)
	ctx := context.Background()
	if err := store.UpsertPeople(ctx, []client.Person{
		{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
		{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com", JobTitle: "Engineer", Department: "Platform"},
		{MRI: "", Name: "Ignored"},
	}); err != nil {
		t.Fatal(err)
	}
	people, err := store.People(ctx, "Rui")
	if err != nil || len(people) != 2 || people[0].Name != "Rui Gaspar" || people[1].Name != "Rui Silva" {
		t.Fatalf("prefix query = %+v err = %v", people, err)
	}
	people, err = store.People(ctx, "rui")
	if err != nil || len(people) != 2 {
		t.Fatalf("case insensitive query = %+v err = %v", people, err)
	}
	person, err := store.People(ctx, "8:orgid:1")
	if err != nil || len(person) != 1 || person[0].Email != "rui.gaspar@example.com" {
		t.Fatalf("mri query = %+v err = %v", person, err)
	}
	person, err = store.People(ctx, "rui.silva@example.com")
	if err != nil || len(person) != 1 || person[0].MRI != "8:orgid:2" {
		t.Fatalf("email query = %+v err = %v", person, err)
	}
	people, err = store.People(ctx, "%")
	if err != nil || len(people) != 0 {
		t.Fatalf("wildcard query should be escaped: %+v err = %v", people, err)
	}
	people, err = store.People(ctx, "Ana_")
	if err != nil || len(people) != 0 {
		t.Fatalf("underscore query should be escaped: %+v err = %v", people, err)
	}
	people, err = store.People(ctx, "")
	if err != nil || len(people) != 0 {
		t.Fatalf("empty query = %+v err = %v", people, err)
	}
	if err := store.UpsertPeople(ctx, []client.Person{{MRI: "8:orgid:1"}}); err != nil {
		t.Fatal(err)
	}
	person, err = store.People(ctx, "8:orgid:1")
	if err != nil || len(person) != 1 || person[0].Name != "Rui Gaspar" || person[0].Email != "rui.gaspar@example.com" || person[0].JobTitle != "Engineer" || person[0].Department != "Platform" {
		t.Fatalf("merge should preserve populated fields: %+v err = %v", person, err)
	}
	if err := store.UpsertPeople(ctx, nil); err != nil {
		t.Fatalf("empty upsert: %v", err)
	}
}
