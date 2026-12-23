# npmp-seminarska-BIO

## Simulator

To use (inside the `simulator/` directory):

```bash
go build ./...
go test ./...
go run . --topologies 1 --samples 100 --seed 42 --workers 8 --output results/example
go build -o bin/npmp-bio .
```

This runs the simulator such that one topology is used and 100 different random samples are tested on it.

Running the simulator produces `summary.yaml`, `examples.yaml` and `parameters.csv` files described in [OUTPUT_SHAPE.md](OUTPUT_SHAPE.md)

## Post-processing
