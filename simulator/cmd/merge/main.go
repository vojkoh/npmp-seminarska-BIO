// Command merge combines the results of one fragmented simulator experiment.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"npmp-bio/merge"
)

func run(args []string) error {
	var p merge.Plan
	fs := flag.NewFlagSet("merge", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: merge --topologies N --samples N --seed N --frags N --output DIR (--input JOB_DIR | DIR ...)")
		fs.PrintDefaults()
	}

	fs.IntVar(&p.Topologies, "topologies", 0, "original topology count (required)")
	fs.IntVar(&p.Samples, "samples", 0, "original shared samples per topology (required)")
	fs.Uint64Var(&p.Seed, "seed", 0, "original seed (required even when zero)")
	fs.IntVar(&p.Frags, "frags", 0, "original array task count (required)")
	fs.StringVar(&p.Input, "input", "", "array job directory containing frag-0 through frag-(N-1); omit for explicit direct inputs")
	fs.StringVar(&p.Output, "output", "", "new final directory, also names the hierarchy (required)")
	fs.IntVar(&p.GroupSize, "group-size", 0, "maximum inputs per group (at least 2); omit to merge directly")
	group := fs.String("group", "", "run only LEVEL:INDEX, e.g. 1:0 for the first group; requires --group-size")
	fs.Parse(args)

	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	for _, name := range []string{"topologies", "samples", "seed", "frags", "output"} {
		if !set[name] {
			return fmt.Errorf("--%s is required", name)
		}
	}
	if set["group-size"] && p.GroupSize < 2 {
		return fmt.Errorf("--group-size must be at least two")
	}

	if fs.NArg() != 0 {
		if set["input"] || set["group-size"] || set["group"] {
			return fmt.Errorf("explicit input directories are for direct merges only; omit --input and group options")
		}
		return p.Direct(p.Output, fs.Args()...)
	}

	if set["group"] {
		l, g, _ := strings.Cut(*group, ":")
		level, err1 := strconv.Atoi(l)
		index, err2 := strconv.Atoi(g)
		if err1 != nil || err2 != nil {
			return fmt.Errorf("--group must be LEVEL:INDEX, e.g. 1:0")
		}
		return p.RunGroup(level, index)
	}
	return p.Run()
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "merge:", err)
		os.Exit(1)
	}
}
