package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"

	"npmp-bio/bio"
)

func main() {
	fs := flag.NewFlagSet("npmp-bio", flag.ExitOnError)
	simOpts := bio.SimulationOptions{Topologies: 1, ParameterSets: 100}
	execOpts := bio.ExecutionOptions{Workers: runtime.GOMAXPROCS(0), Frags: 1}
	var seed uint64
	output := "results/simulate"

	fs.IntVar(&simOpts.Topologies, "topologies", simOpts.Topologies, "number of topologies")
	fs.IntVar(&simOpts.ParameterSets, "samples", simOpts.ParameterSets, "number of shared parameter sets per topology")
	fs.Uint64Var(&seed, "seed", seed, "random seed")
	fs.StringVar(&output, "output", output, "new output directory")
	fs.IntVar(&execOpts.Workers, "workers", execOpts.Workers, "parallel workers (set to allocated CPUs on Slurm)")
	fs.IntVar(&execOpts.FragID, "frag-id", execOpts.FragID, "zero-based array task index")
	fs.IntVar(&execOpts.Frags, "frags", execOpts.Frags, "total array tasks; all tasks must use the same seed and counts")

	fs.Parse(os.Args[1:])

	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "error: unexpected arguments: %q\n", fs.Args())
		os.Exit(2)
	}

	if err := bio.Run(output, simOpts, seed, execOpts); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	fmt.Fprintf(os.Stdout, "Saved simulations to %s\n", output)
}
