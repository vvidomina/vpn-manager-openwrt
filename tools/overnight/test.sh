#!/bin/sh
# Host tests for the overnight runner. No router, no provider, no network.
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$ROOT_DIR"

PYTHON=${PYTHON:-python3}
"$PYTHON" -m unittest discover -s tools/overnight/tests -t tools/overnight -v
