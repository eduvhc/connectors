package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
)

type page struct {
	Items     []string `json:"items"`
	Truncated bool     `json:"truncated,omitempty"`
}

func TestFit(t *testing.T) {
	items := []string{"a", "b", strings.Repeat("c", 50)}
	build := func(kept []string, truncated bool) page { return page{Items: kept, Truncated: truncated} }
	if got := mcpserver.Fit(items, 1000, false, build); len(got.Items) != 3 || got.Truncated {
		t.Fatalf("fits = %+v", got)
	}
	if got := mcpserver.Fit(items, 40, false, build); len(got.Items) != 2 || !got.Truncated || got.Items[0] != "a" {
		t.Fatalf("drop back = %+v", got)
	}
	if got := mcpserver.Fit([]string{strings.Repeat("c", 50), "a", "b"}, 40, true, build); len(got.Items) != 2 || got.Items[0] != "a" {
		t.Fatalf("drop front = %+v", got)
	}
	if got := mcpserver.Fit([]string{strings.Repeat("c", 50)}, 10, false, build); len(got.Items) != 0 || !got.Truncated {
		t.Fatalf("nothing fits = %+v", got)
	}
	if got := mcpserver.Fit[string](nil, 10, false, build); got.Items == nil || got.Truncated {
		t.Fatalf("nil = %+v", got)
	}
}

func TestLimit(t *testing.T) {
	for _, c := range [][4]int{{0, 10, 50, 10}, {-3, 10, 50, 10}, {7, 10, 50, 7}, {99, 10, 50, 50}, {99, 10, 0, 99}} {
		if got := mcpserver.Limit(c[0], c[1], c[2]); got != c[3] {
			t.Fatalf("Limit(%d, %d, %d) = %d", c[0], c[1], c[2], got)
		}
	}
}
