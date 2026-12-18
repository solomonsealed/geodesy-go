"""Python oracle for the geodesy-go consistency tests: pyproj, and the PROJ
it bundles.

Reads JSON requests, one per line, from stdin and answers each with one
JSON line on stdout: {"ok": ...result...} or {"error": "...", "type": "..."}.
The requests and answers are geozarr-go's, so that its recordings replay
here.

Run by the Go tests (GEODESY_PYTHON=.venv/bin/python go test ./consistency);
it can also be driven by hand:

    echo '{"op": "versions"}' | .venv/bin/python -I consistency/oracle.py
"""

import json
import sys
import warnings

warnings.simplefilter("ignore")

import numpy as np  # noqa: E402

OPS = {}


def op(fn):
    OPS[fn.__name__.removeprefix("op_")] = fn
    return fn


@op
def op_versions(req):
    import pyproj

    return {
        "python": sys.version.split()[0],
        "numpy": np.__version__,
        "pyproj": pyproj.__version__,
        "proj": pyproj.proj_version_str,
    }


# ---------------------------------------------------------------------------
# Coordinate reference systems (pyproj, PROJ)


def crs_of(spec):
    import pyproj

    return pyproj.CRS.from_user_input(spec)


@op
def op_crs_definitions(req):
    crs = crs_of(req["crs"])

    def safe(fn):
        try:
            return fn()
        except Exception:  # some forms cannot represent every CRS
            return None

    aou = crs.area_of_use
    return {
        "name": crs.name,
        "is_geographic": crs.is_geographic,
        "wkt1": safe(lambda: crs.to_wkt("WKT1_GDAL")),
        "wkt2_2015": safe(lambda: crs.to_wkt("WKT2_2015")),
        "wkt2_2019": safe(lambda: crs.to_wkt("WKT2_2019")),
        "esri": safe(lambda: crs.to_wkt("WKT1_ESRI")),
        "projjson": safe(lambda: crs.to_json()),
        "proj4": safe(lambda: crs.to_proj4()),
        "bounds": list(aou.bounds) if aou else None,
    }


def finite_or_none(v):
    v = float(v)
    return v if np.isfinite(v) else None


@op
def op_crs_transform(req):
    import pyproj

    crs = crs_of(req["crs"])
    # A rotated pole CRS is its own geodetic CRS: transform from its base.
    src = crs.source_crs if crs.is_derived and crs.is_geographic else crs.geodetic_crs
    t = pyproj.Transformer.from_crs(src, crs, always_xy=True)
    pts = np.array(req["points"], dtype="f8").reshape(-1, 2)
    direction = pyproj.enums.TransformDirection.INVERSE if req.get("inverse") else pyproj.enums.TransformDirection.FORWARD
    x, y = t.transform(pts[:, 0], pts[:, 1], direction=direction, errcheck=False)
    return {"points": [[finite_or_none(a), finite_or_none(b)] for a, b in zip(np.atleast_1d(x), np.atleast_1d(y))], "pipeline": t.definition}


# ---------------------------------------------------------------------------


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
            if req.get("op") == "exit":
                break
            res = {"ok": OPS[req["op"]](req)}
        except Exception as e:  # report every failure to the caller
            res = {"error": f"{type(e).__name__}: {e}", "type": type(e).__name__}
        sys.stdout.write(json.dumps(res) + "\n")
        sys.stdout.flush()


if __name__ == "__main__":
    main()
