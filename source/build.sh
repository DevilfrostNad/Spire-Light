#!/usr/bin/env bash
# Build both mod ZIPs and the offline material viewer on Linux.
# Requires g++ with C++17 and OpenMP, Python 3.11+ with NumPy and zlib,
# Node.js 18+, Bash and GNU coreutils. No game files are needed.
set -euo pipefail

if (( $# > 1 )) || [[ $# == 1 && $1 != --verify ]]; then
    echo "Usage: bash build.sh [--verify]" >&2
    exit 2
fi

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
src=$PWD
stage=$(mktemp -d "$src/.spire-build.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
cd -- "$stage"
mkdir -p work/{full,lite}/{override,lighting,looks}

# pack.py uses assertions to verify image channels and archive integrity.
unset PYTHONOPTIMIZE
export PYTHONUTF8=1
export PYTHONDONTWRITEBYTECODE=1
export OMP_NUM_THREADS=${OMP_NUM_THREADS:-2}
g++ -std=c++17 -O3 -ffp-contract=off -fopenmp "$src/tools/plates.cpp" -o plates
./plates
python3 "$src/tools/config.py"
python3 "$src/tools/readme.py"
python3 "$src/check_mod.py" work/full
python3 "$src/check_mod.py" work/lite
python3 "$src/tools/test_maps.py"
python3 "$src/tools/pack.py"
cp -- "$src/lab-template.html" .
node "$src/tools/lab.cjs"
node "$src/tools/test-lab.cjs"

# Compare the actual output with the published release before replacing files.
# Other zlib versions may compress the same ZIP entries differently.
if [[ ${1:-} == --verify ]]; then
    sha256sum --check "$src/SHA256SUMS"
fi
mv -- Spire-Light-*.zip Spire-Light-Materials.html "$src/"
