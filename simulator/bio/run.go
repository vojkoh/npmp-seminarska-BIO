package bio

import (
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	"github.com/cuber-it/go-ode/ode"
)

// SimulationOptions specifies how many topologies and shared parameter sets to sample.
type SimulationOptions struct {
	Topologies, ParameterSets int
}

// Validate checks the sample counts against the available topologies and job count limit.
func (opts SimulationOptions) Validate(graphs []Topology) error {
	if opts.Topologies < 1 || opts.Topologies > len(graphs) || opts.ParameterSets < 1 {
		return fmt.Errorf("Use 1–%d topologies and a positive number of parameter sets", len(graphs))
	}
	if opts.ParameterSets > int(^uint(0)>>1)/opts.Topologies {
		return fmt.Errorf("topologies × parameter sets exceeds the supported job count")
	}
	return nil
}

// ExecutionOptions controls worker concurrency and zero-based array fragmentation.
type ExecutionOptions struct {
	Workers int
	FragID  int
	Frags   int
}

// Validate checks the worker count and zero-based fragment bounds.
func (opts ExecutionOptions) Validate() error {
	if opts.Workers < 1 {
		return fmt.Errorf("workers must be positive")
	}
	if opts.Frags < 1 || opts.FragID < 0 || opts.FragID >= opts.Frags {
		return fmt.Errorf("frags must be positive and frag-id must be in [0, frags)")
	}
	return nil
}

type runResult struct {
	logic     Logic
	rejection SimulationError
	class     string
	distance  *float64
	trace     []float64
}

type pairResult struct {
	topologyID, parameterSetID int
	graph                      Topology
	runs                       [2]runResult
	err                        error
}

var edgeNames = [...]string{"AA", "AB", "AC", "BA", "BB", "BC", "CA", "CB", "CC"}

const timeCount = 101

// SimulationError is a rejected baseline or an unsuccessful solve.
type SimulationError string

func (e SimulationError) Error() string { return string(e) }

func number(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }

func writeParametersCSV(output string, parameterSets []Parameters, seed uint64) (err error) {
	f, err := os.Create(filepath.Join(output, "parameters.csv"))
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.UseCRLF = true
	defer func() {
		w.Flush()
		err = errors.Join(err, w.Error(), f.Close())
	}()

	header := []string{"sample_id", "seed", "tau_A", "tau_B", "tau_C"}
	for _, prefix := range []string{"K_", "n_"} {
		for _, edge := range edgeNames {
			header = append(header, prefix+edge)
		}
	}
	if err := w.Write(header); err != nil {
		return err
	}
	for id, p := range parameterSets {
		row := []string{strconv.Itoa(id), strconv.FormatUint(seed, 10)}
		for _, x := range p.Tau {
			row = append(row, number(x))
		}
		for _, r := range p.K {
			for _, x := range r {
				row = append(row, number(x))
			}
		}
		for _, r := range p.N {
			for _, x := range r {
				row = append(row, strconv.Itoa(x))
			}
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return nil
}

func writeRunsCSV(output string, simulationResults <-chan pairResult) (err error) {
	f, err := os.Create(filepath.Join(output, "runs.csv"))
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.UseCRLF = true
	defer func() {
		w.Flush()
		err = errors.Join(err, w.Error(), f.Close())
	}()

	header := append([]string{"topology_id", "sample_id"}, edgeNames[:]...)
	header = append(header, "logic", "status", "response_class", "dtw")
	for t := 0; t < timeCount; t++ {
		header = append(header, fmt.Sprintf("C_%d", t))
	}
	if err := w.Write(header); err != nil {
		return err
	}

	key := make([]string, 0, len(header))
	for pair := range simulationResults {
		if pair.err != nil {
			return pair.err
		}
		key = append(key[:0], strconv.Itoa(pair.topologyID), strconv.Itoa(pair.parameterSetID))
		for _, edges := range pair.graph {
			for _, edge := range edges {
				key = append(key, strconv.Itoa(edge))
			}
		}
		for _, run := range pair.runs {
			row := append(key, run.logic.String())
			if run.rejection != "" {
				row = append(row, string(run.rejection))
				row = append(row, make([]string, 2+timeCount)...)
			} else {
				distance := ""
				if run.distance != nil {
					distance = number(*run.distance)
				}
				row = append(row, "ok", run.class, distance)
				for _, x := range run.trace {
					row = append(row, number(x))
				}
			}
			if err := w.Write(row); err != nil {
				return err
			}
		}
	}
	return nil
}

// SimulateSingle returns the C response to a stimulus step using AND or OR regulation.
func SimulateSingle(graph Topology, params Parameters, logic Logic) ([]float64, error) {
	solve := func(initial State, stimulus float64, times []float64) ([][]float64, error) {
		const failed = SimulationError("solver_failed")
		end := times[len(times)-1]
		if !(end > 0) || math.IsInf(end, 0) {
			return nil, failed
		}
		solution, err := ode.Solve(func(_ float64, y []float64) []float64 {
			rate := derivatives(State(y), graph, params, logic, stimulus)
			return rate[:]
		}, [2]float64{0, end}, initial[:], ode.Options{
			Method: ode.RK45(), RTol: 1e-9, ATol: 1e-12, TEval: times,
		})
		if err != nil || len(solution.Y) != len(times) {
			return nil, failed
		}
		for _, state := range solution.Y {
			for _, value := range state {
				if math.IsNaN(value) || math.IsInf(value, 0) || value < -1e-10 {
					return nil, failed
				}
			}
		}
		return solution.Y, nil
	}

	const baselineStimulus = 0.06
	warmup := 40 * max(params.Tau[0], params.Tau[1], params.Tau[2])
	baseline, err := solve(State{0.1, 0.1, 0.1}, baselineStimulus, []float64{warmup})
	if err != nil {
		return nil, err
	}
	state := State(baseline[0])
	for _, value := range derivatives(state, graph, params, logic, baselineStimulus) {
		if math.Abs(value) > 1e-7 {
			return nil, SimulationError("baseline_unsettled")
		}
	}
	for _, value := range state {
		if value <= 0.001 {
			return nil, SimulationError("baseline_low")
		}
	}
	times := make([]float64, timeCount)
	for i := range times {
		times[i] = float64(i)
	}
	states, err := solve(state, 0.6, times)
	if err != nil {
		return nil, err
	}
	trace := make([]float64, len(states))
	for i, state := range states {
		trace[i] = state[2]
	}
	return trace, nil
}

func simulatePair(topologyID, parameterSetID int, graph Topology, params Parameters, refs []Reference) pairResult {
	pair := pairResult{topologyID: topologyID, parameterSetID: parameterSetID, graph: graph}
	for i, logic := range [...]Logic{AND, OR} {
		run := &pair.runs[i]
		run.logic = logic
		trace, err := SimulateSingle(graph, params, logic)
		if err != nil {
			if !errors.As(err, &run.rejection) {
				return pairResult{err: fmt.Errorf("simulation: %w", err)}
			}
			continue
		}
		run.trace = trace
		run.class, run.distance = Classify(trace, refs)
	}
	return pair
}

// simulate sends a fragment's pairs in serial order and closes results when done.
func simulate(graphs []Topology, selected []int, parameterSets []Parameters, refs []Reference, opts ExecutionOptions, results chan<- pairResult) {
	defer close(results)

	sampleCount := len(parameterSets)
	total := len(selected) * sampleCount
	if opts.FragID >= total {
		return
	}
	count := 1 + (total-1-opts.FragID)/opts.Frags
	workers := min(opts.Workers, count)
	window := workers + min(workers, count-workers)
	// Give every queued job its own slot so workers can finish out of order.
	slots := make([]chan pairResult, window)
	for i := range slots {
		slots[i] = make(chan pairResult, 1)
	}
	jobs := make(chan int, window)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for index := range jobs {
				ordinal := opts.FragID + index*opts.Frags
				topologyID := selected[ordinal/sampleCount]
				parameterSetID := ordinal % sampleCount
				slots[index%window] <- simulatePair(topologyID, parameterSetID, graphs[topologyID], parameterSets[parameterSetID], refs)
			}
		}()
	}

	for index := range window {
		jobs <- index
	}
	for next := range count {
		pair := <-slots[next%window]
		results <- pair
		if pair.err != nil {
			break
		}
		if next < count-window {
			jobs <- next + window
		}
	}
	close(jobs)
	wg.Wait()
}

// Run writes paired AND/OR simulations and parameters to a new output directory.
func Run(output string, simOpts SimulationOptions, seed uint64, execOpts ExecutionOptions) error {
	graphs := ReachableTopologies()

	if err := simOpts.Validate(graphs); err != nil {
		return err
	}

	if err := execOpts.Validate(); err != nil {
		return err
	}

	rng := rand.New(rand.NewPCG(seed, seed))
	selected := rng.Perm(len(graphs))[:simOpts.Topologies]
	sort.Ints(selected)
	parameterSets := GenerateParameters(simOpts.ParameterSets, seed)
	refs, err := LoadReferences()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(output, 0o755); err != nil {
		return err
	}

	if err := writeParametersCSV(output, parameterSets, seed); err != nil {
		return err
	}

	simulationResults := make(chan pairResult)
	go simulate(graphs, selected, parameterSets, refs, execOpts, simulationResults)
	if err := writeRunsCSV(output, simulationResults); err != nil {
		// Let the simulation goroutine finish if the writer exits early.
		for range simulationResults {
		}
		return err
	}

	return nil
}
