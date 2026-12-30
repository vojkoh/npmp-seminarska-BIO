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

// A selected example is the complete pair, including the original traces.
type pairResult struct {
	TopologyID int       `yaml:"topology_id"`
	SampleID   int       `yaml:"sample_id"`
	AND        runResult `yaml:"AND"`
	OR         runResult `yaml:"OR"`
	err        error
}

type runResult struct {
	Status        string               `yaml:"status"`
	Class         string               `yaml:"class,omitempty"`
	UnknownReason string               `yaml:"unknown_reason,omitempty"`
	DTW           *float64             `yaml:"dtw,omitempty"`
	Trace         []float64            `yaml:"trace,omitempty,flow"`
	Baseline      *baselineDiagnostics `yaml:"baseline,omitempty"`
}

var edgeNames = [...]string{"AA", "AB", "AC", "BA", "BB", "BC", "CA", "CB", "CC"}

const (
	timeStart = 0
	timeStep  = 1
	timeCount = 101
)

type baselineDiagnostics struct {
	A                float64 `yaml:"A"`
	B                float64 `yaml:"B"`
	C                float64 `yaml:"C"`
	MaxAbsDerivative float64 `yaml:"max_abs_derivative"`
}

// SimulationError is a rejected baseline or an unsuccessful solve.
type SimulationError string

func (e SimulationError) Error() string { return string(e) }

func number(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }

// ParameterHeader returns the shared sample table's columns in writer order.
func ParameterHeader() []string {
	header := []string{"sample_id", "seed", "tau_A", "tau_B", "tau_C"}
	for _, prefix := range []string{"K_", "n_"} {
		for _, edge := range edgeNames {
			header = append(header, prefix+edge)
		}
	}
	return header
}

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

	if err := w.Write(ParameterHeader()); err != nil {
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

// SimulateSingle returns the C response to a stimulus step using AND or OR regulation.
func SimulateSingle(graph Topology, params Parameters, logic Logic) ([]float64, error) {
	trace, _, err := simulateSingle(graph, params, logic)
	return trace, err
}

func simulateSingle(graph Topology, params Parameters, logic Logic) ([]float64, *baselineDiagnostics, error) {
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
		return nil, nil, err
	}

	state := State(baseline[0])
	var maxAbsDerivative float64
	for _, value := range derivatives(state, graph, params, logic, baselineStimulus) {
		if magnitude := math.Abs(value); magnitude > maxAbsDerivative {
			maxAbsDerivative = magnitude
		}
	}

	reject := func(err error) ([]float64, *baselineDiagnostics, error) {
		return nil, &baselineDiagnostics{state[0], state[1], state[2], maxAbsDerivative}, err
	}
	if maxAbsDerivative > 1e-7 {
		return reject(SimulationError("baseline_unsettled"))
	}
	for _, value := range state {
		if value <= 0.001 {
			return reject(SimulationError("baseline_low"))
		}
	}

	times := make([]float64, timeCount)
	for i := range times {
		times[i] = float64(timeStart + i*timeStep)
	}
	states, err := solve(state, 0.6, times)
	if err != nil {
		return reject(err)
	}

	trace := make([]float64, len(states))
	for i, state := range states {
		trace[i] = state[2]
	}
	return trace, nil, nil
}

func simulatePair(topologyID, sampleID int, graph Topology, params Parameters, refs []Reference) pairResult {
	pair := pairResult{TopologyID: topologyID, SampleID: sampleID}
	pair.AND, pair.err = simulateRule(graph, params, AND, refs)
	if pair.err != nil {
		return pair
	}

	pair.OR, pair.err = simulateRule(graph, params, OR, refs)
	return pair
}

func simulateRule(graph Topology, params Parameters, logic Logic, refs []Reference) (runResult, error) {
	trace, baseline, err := simulateSingle(graph, params, logic)
	if err != nil {
		// A rejection counts as an attempt and must not prevent the other run.
		var rejection SimulationError
		if errors.As(err, &rejection) {
			return runResult{Status: string(rejection), Baseline: baseline}, nil
		}
		return runResult{}, fmt.Errorf("simulation: %w", err)
	}

	class, distance := Classify(trace, refs)
	return successfulRun(class, distance, trace), nil
}

func successfulRun(class string, distance *float64, trace []float64) runResult {
	run := runResult{Status: "ok", Class: class, DTW: distance, Trace: trace}
	if class == "unknown" {
		run.UnknownReason = unknownReason(distance)
	}
	return run
}

// Classify skips DTW for a flat response.
func unknownReason(distance *float64) string {
	if distance == nil {
		return "flat"
	}
	return "dtw"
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
				sampleID := ordinal % sampleCount
				pair := simulatePair(topologyID, sampleID, graphs[topologyID], parameterSets[sampleID], refs)
				slots[index%window] <- pair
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

// The ordinal used for fragmentation depends on the sorted selection, not on
// the numeric topology ID itself. The merger must reconstruct this same order.
func selectTopologyIDs(available, count int, seed uint64) []int {
	rng := rand.New(rand.NewPCG(seed, seed))
	selected := rng.Perm(available)[:count]
	sort.Ints(selected)
	return selected
}

// Run writes a paired AND/OR analysis summary, examples and parameters to a new output directory.
func Run(output string, simOpts SimulationOptions, seed uint64, execOpts ExecutionOptions) error {
	graphs := ReachableTopologies()

	if err := simOpts.Validate(graphs); err != nil {
		return err
	}

	if err := execOpts.Validate(); err != nil {
		return err
	}

	selected := selectTopologyIDs(len(graphs), simOpts.Topologies, seed)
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

	results := make(chan pairResult)
	go simulate(graphs, selected, parameterSets, refs, execOpts, results)

	a := newAnalysis()
	var pairErr error
	for pair := range results {
		// Drain the channel even after the first error so workers can finish.
		if pairErr == nil {
			pairErr = a.add(pair)
		}
	}

	if pairErr != nil {
		return pairErr
	}
	return a.write(output)
}
