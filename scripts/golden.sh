#!/usr/bin/env bash

# Copyright 2026 OSS Container Tools
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
set -euo pipefail

DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"

RED='\033[0;31m'
GREEN='\033[0;32m'
RESET='\033[0m'

FLAGS=(
  "-tags=dfunset,dfreset"
  "-race"
  "-cover"
  "-coverprofile=out/coverage.out"
  "-timeout=120s"
  "-v"
)
EXTRA_FLAGS=()

if [[ -n ${TESTS:-} ]]; then
  EXTRA_FLAGS+=("-run /${TESTS}")
fi
if [[ -n ${UPDATE:-} ]]; then
  EXTRA_FLAGS+=("--update")
fi

echo "Running go tests..."
export KANIKO_DIR="/kaniko"
go test ${FLAGS[@]} ./golden/golden_test.go ${EXTRA_FLAGS[@]} \
  | sed ''/PASS/s//$(printf "${GREEN}PASS${RESET}")/'' \
  | sed ''/FAIL/s//$(printf "${RED}FAIL${RESET}")/''
