# Contributing to geodesy-go

Use the Go version in [go.mod](go.mod). The [first example](README.md#first-example)
moves a survey point between frames, and is taken from
[`ExampleNewTransformer`](frame/example_test.go), which `go test` runs.

## Run the checks

From a clean checkout, run the shared offline check.

```sh
./scripts/check
```

It checks formatting, module tidiness and vet, builds for js/wasm and
wasip1/wasm, and runs the tests under the race detector with `GOWORK=off`, in
the root module and in [projgrid](projgrid), a module of its own. It needs no
network, PROJ or Python. See [Testing](README.md#testing).

CI's `verify` job also runs Staticcheck. Use the same pinned version locally
with `GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`, in
the root and in `projgrid`.

The live comparisons are opt-in. `GEODESY_PROJ=1` reads PROJ's grids from the
CDN and compares with PROJ's `cct` and `cs2cs` if they are installed:

```sh
cd projgrid && GEODESY_PROJ=1 go test -run Live -v .
```

`GEODESY_PYTHON` compares every built-in CRS with pyproj, at the versions
[requirements.txt](consistency/requirements.txt) pins:

```sh
python3.13 -m venv .venv
.venv/bin/pip install -r consistency/requirements.txt
GEODESY_PYTHON=.venv/bin/python go test ./consistency/
```

## Review a change

- Coordinates and heights match PROJ. A test records the command that gives
  its expected values (`cs2cs`, `cct` or `projinfo`), as
  [survey_test.go](frame/survey_test.go),
  [datum_shifts.txt](testdata/datum_shifts.txt) and
  [vgrid_test.go](vgrid_test.go) do, with the PROJ version. Datum shifts
  agree to 1 µm, heights through GTX grids to 1e-9 m.
- A height or position this package can't place is an error callers can
  test with `errors.Is`, never a value left unshifted. Say which sentinel a
  new failure wraps.
- Fixtures cropped from PROJ's grids say where they come from, as
  [testdata/README.md](testdata/README.md) does, and keep the nodes the
  source grid has.
- Where two implementations disagree, test both against PROJ and record the
  decision with its evidence in [DECISIONS.md](DECISIONS.md).
- CI actions are pinned to release commits with the release in a comment, and
  Dependabot proposes Go module and action updates weekly. Pin a new action
  the same way, and review a pin update as [ci.yml](.github/workflows/ci.yml)
  describes.
- Target `main` for independent PRs. Target the parent branch for a dependent
  PR and say which PR merges first. For changes spanning repos, link the
  provider PR and test the consumer with a fetchable module version and
  `GOWORK=off`.
- `projgrid` requires the root module at a pseudo-version, and a `replace`
  builds it against the root beside it here. A change to both lands in the
  root first; then `projgrid` requires that commit.
