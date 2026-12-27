package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The README lists every route of the server, and no other, with their number.
func TestReadmeListsEveryRoute(t *testing.T) {
	code, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := strings.ReplaceAll(string(b), "\r\n", "\n")
	var routes, listed []string
	for _, m := range regexp.MustCompile(`mux\.Handle(?:Func)?\("([A-Z]+ [^"]+)"`).FindAllStringSubmatch(string(code), -1) {
		routes = append(routes, m[1])
	}
	_, section, _ := strings.Cut(readme, "### Routes\n")
	section, _, _ = strings.Cut(section, "\n###")
	for _, m := range regexp.MustCompile(`(?m)^(GET|POST|PUT|DELETE) +(/[^\s?]+)`).FindAllStringSubmatch(section, -1) {
		listed = append(listed, m[1]+" "+m[2])
	}
	if len(routes) == 0 || len(routes) != strings.Count(string(code), "mux.Handle") {
		t.Fatalf("read %d routes of main.go", len(routes))
	}
	for _, r := range routes {
		if !slices.Contains(listed, r) {
			t.Errorf("the README lacks %s", r)
		}
	}
	for _, r := range listed {
		if !slices.Contains(routes, r) {
			t.Errorf("the README has %s, and the server does not", r)
		}
	}
	for _, m := range regexp.MustCompile(`(?i)(\d+) endpoints`).FindAllStringSubmatch(readme, -1) {
		if m[1] != fmt.Sprint(len(routes)) {
			t.Errorf("the README says %q, and there are %d", m[0], len(routes))
		}
	}
}
