#!/usr/bin/env bash
# Exports the ABIs of the deployable contracts to contracts/abi/ so the API, relayer, indexer and
# frontend read them from one stable place. Run from contracts/ after changing a contract:
#   ./script/export-abi.sh
set -euo pipefail

cd "$(dirname "$0")/.."

contracts=(
  "src/GaslessForwarder.sol:GaslessForwarder"
  "src/examples/ExampleRegistry.sol:ExampleRegistry"
)

mkdir -p abi
for contract in "${contracts[@]}"; do
  name="${contract##*:}"
  forge inspect "$contract" abi --json > "abi/${name}.json"
  echo "abi/${name}.json"
done
