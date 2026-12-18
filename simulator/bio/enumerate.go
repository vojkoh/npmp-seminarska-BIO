// Package bio simulates and classifies three-node regulatory networks.
package bio

import "fmt"

// Rows are sources; columns are targets. Self-regulation is allowed.
type Topology [3][3]int

// GenerateTopologies returns all signed labelled graphs in stable order.
func GenerateTopologies() []Topology {
	graphs := make([]Topology, 19683)
	for id := range graphs {
		x := id
		for i := 8; i >= 0; i-- {
			graphs[id][i/3][i%3] = x%3 - 1
			x /= 3
		}
	}
	return graphs
}

func hasInputOutputPath(graph Topology) bool {
	return graph[0][2] != 0 || (graph[0][1] != 0 && graph[1][2] != 0)
}

// HasInputOutputPath validates edges and checks whether A can reach C.
func HasInputOutputPath(graph Topology) (bool, error) {
	for _, row := range graph {
		for _, edge := range row {
			if edge < -1 || edge > 1 {
				return false, fmt.Errorf("edges must be -1, 0 or 1")
			}
		}
	}
	return hasInputOutputPath(graph), nil
}

// ReachableTopologies filters the generated graphs to those with an A-to-C path.
func ReachableTopologies() []Topology {
	var graphs []Topology
	for _, graph := range GenerateTopologies() {
		if hasInputOutputPath(graph) {
			graphs = append(graphs, graph)
		}
	}
	return graphs
}
