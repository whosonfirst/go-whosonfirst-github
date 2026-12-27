package main

import (
	"flag"
	"testing"
)

func TestRepositoryFilter(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		repo string
		want bool
	}{
		{"default", nil, "whosonfirst-data-us", true},
		{"outside default", nil, "other", false},
		{"override default", []string{"-prefix=other"}, "whosonfirst-data-us", false},
		{"empty prefix", []string{"-prefix="}, "other", true},
		{"empty exclusion", []string{"-exclude="}, "whosonfirst-data-us", true},
		{"first prefix", []string{"-prefix=a", "-prefix=b"}, "alpha", true},
		{"second prefix", []string{"-prefix=a", "-prefix=b"}, "beta", true},
		{"neither prefix", []string{"-prefix=a", "-prefix=b"}, "gamma", false},
		{"first exclusion wins", []string{"-prefix=a", "-exclude=al", "-exclude=ab"}, "alpha", false},
		{"second exclusion wins", []string{"-prefix=", "-exclude=al", "-exclude=be"}, "beta", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := flag.NewFlagSet(t.Name(), flag.ContinueOnError)
			matches := repositoryFilter(fs)
			if err := fs.Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			if got := matches(tc.repo); got != tc.want {
				t.Errorf("matches(%q) = %t, want %t", tc.repo, got, tc.want)
			}
		})
	}
}
