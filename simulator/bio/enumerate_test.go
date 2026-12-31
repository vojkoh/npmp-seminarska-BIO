package bio_test

import (
	"testing"

	"npmp-bio/bio"
)

func TestEnumeration(t *testing.T) {
	all, reachable := bio.GenerateTopologies(), bio.ReachableTopologies()
	if len(all) != 19683 || len(reachable) != 16038 {
		t.Fatal(len(all), len(reachable))
	}
	seen := make(map[bio.Topology]bool)
	for _, graph := range all {
		if seen[graph] {
			t.Fatal("duplicate graph")
		}
		seen[graph] = true
	}
	for _, test := range []struct {
		graph bio.Topology
		want  bool
	}{
		{bio.Topology{{0, -1, 0}, {0, 0, 1}, {0, 0, 0}}, true},
		{bio.Topology{{0, 0, 1}, {0, 0, 0}, {0, 0, 0}}, true},
		{bio.Topology{{1, 0, 0}, {0, 0, 0}, {1, 0, 1}}, false},
	} {
		got, err := bio.HasInputOutputPath(test.graph)
		if err != nil || got != test.want {
			t.Fatal(got, err)
		}
	}
	if _, err := bio.HasInputOutputPath(bio.Topology{{0, 0, 2}}); err == nil {
		t.Fatal("invalid edge accepted")
	}
}
