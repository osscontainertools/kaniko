# Copyright 2018 Google LLC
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

# Bump these on release
VERSION_MAJOR ?= 1
VERSION_MINOR ?= 29
VERSION_BUILD ?= 3

VERSION ?= v$(VERSION_MAJOR).$(VERSION_MINOR).$(VERSION_BUILD)
VERSION_PACKAGE = $(REPOPATH/pkg/version)

SHELL := /bin/bash
GOOS ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)
ORG := github.com/osscontainertools
PROJECT := kaniko
REGISTRY?=gcr.io/kaniko-project

REPOPATH ?= $(ORG)/$(PROJECT)
VERSION_PACKAGE = $(REPOPATH)/pkg/version

GO_LDFLAGS := '-extldflags "-static"
GO_LDFLAGS += -X $(VERSION_PACKAGE).version=$(VERSION)
GO_LDFLAGS += -w -s # Drop debugging symbols.
GO_LDFLAGS += -buildid= # Drop build ID to make builds reproducible.
GO_LDFLAGS += $(if $(RACE),-linkmode=external) # -race needs cgo, -extldflags only applies to the external linker
GO_LDFLAGS += '

EXECUTOR_PACKAGE = $(REPOPATH)/cmd/executor
WARMER_PACKAGE = $(REPOPATH)/cmd/warmer
KANIKO_PROJECT = $(REPOPATH)/kaniko
BUILD_ARG ?=
COVER ?=
RACE ?=
# archive/tar stays instrumented, excluding it reports false races in go-containerregistry's push
# bufio is excluded because compress/flate reads gzip layers from it one byte at a time
# klauspost/compress stays instrumented, excluding it reports false races between two zstd decoders of one layer
# compress/zlib stays instrumented, excluding it reports false races in go-git's clone
RACE_GCFLAGS := -gcflags='compress/...=-race=false' -gcflags='compress/zlib=' -gcflags='hash/...=-race=false' -gcflags='bufio=-race=false' -gcflags='github.com/minio/highwayhash=-race=false'
# the image has no glibc NSS for cgo user and host lookups
RACE_TAGS := ,netgo,osusergo

# Force using Go Modules and always read the dependencies from
# the `vendor` folder.
# Remove VCS and path to make builds reproducible.
export GO111MODULE = on
export GOFLAGS = -mod=vendor -buildvcs=false -trimpath

export GO_TAGS = otel,git,google,aws,azure,dfunset

.PHONY: FORCE
FORCE:

out/executor: FORCE ## Build the executor binary (default)
	GOARCH=$(GOARCH) GOOS=$(GOOS) CGO_ENABLED=$(if $(RACE),1,0) go build -tags $(GO_TAGS)$(if $(RACE),$(RACE_TAGS)) $(if $(COVER),-cover) $(if $(RACE),-race $(RACE_GCFLAGS)) -ldflags $(GO_LDFLAGS) -o $@ $(EXECUTOR_PACKAGE)

out/executor-slim: FORCE
	GOARCH=$(GOARCH) GOOS=$(GOOS) CGO_ENABLED=$(if $(RACE),1,0) go build -tags dfunset$(if $(RACE),$(RACE_TAGS)) $(if $(COVER),-cover) $(if $(RACE),-race $(RACE_GCFLAGS)) -ldflags $(GO_LDFLAGS) -o $@ $(EXECUTOR_PACKAGE)

out/warmer: FORCE ## Build the warmer binary
	GOARCH=$(GOARCH) GOOS=$(GOOS) CGO_ENABLED=$(if $(RACE),1,0) go build -tags $(GO_TAGS)$(if $(RACE),$(RACE_TAGS)) $(if $(COVER),-cover) $(if $(RACE),-race $(RACE_GCFLAGS)) -ldflags $(GO_LDFLAGS) -o $@ $(WARMER_PACKAGE)

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_\/-]+:.*## / {printf "  \033[36m%-26s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: k3s-setup
k3s-setup: ## Start a k3s cluster for the k8s integration tests
	@ ./scripts/k3s-setup.sh

.PHONY: local-registries
local-registries: ## Start the local registries for the integration tests
	@ ./scripts/setup-tls-registry-creds.sh
	@ docker compose -f scripts/local-registries.compose.yaml up -d --wait

.PHONY: test
test: out/executor ## Run unit tests, license header check and lint
	@ ./scripts/test.sh

test-with-coverage: test ## Run unit tests and open the coverage report
	go tool cover -html=out/coverage.out

.PHONY: golden
golden: out/executor ## Run golden tests (UPDATE=1 to rewrite, TESTS=<pattern> to filter)
	@ ./scripts/golden.sh

.PHONY: gobra
gobra: ## Verify the code between // gobra start and // gobra end
	rm -rf out/_gobra
	for f in $$(grep -rlx --include='*.go' '// gobra start' pkg cmd); do mkdir -p "out/_gobra/$$(dirname "$$f")" && awk -f hack/gobra-extract.awk "$$f" "$$f" > "out/_gobra/$$f" || exit 1; done
	docker run --rm -v $(CURDIR):/work:ro ghcr.io/viperproject/gobra@sha256:11876e2d20efe71560db6fa963ed4d537b0c0e7ca277e9416a17e2b4d0aa1910 --projectRoot /work/out/_gobra -I /work/formal/stubs -r

.PHONY: lint
lint: ## Run golangci-lint
	@tool="$$(go -C tools tool -n golangci-lint)" && "$$tool" run

.PHONY: fmt
fmt: ## Fix formatting with golangci-lint
	@tool="$$(go -C tools tool -n golangci-lint)" && "$$tool" fmt

.PHONY: boilerplate
boilerplate: ## Check license headers
	@ ./hack/boilerplate.sh

.PHONY: integration-test
integration-test: ## Run all integration tests
	@ ./scripts/integration-test.sh

.PHONY: integration-test-run
integration-test-run: ## Run TestRun integration tests (DOCKERFILE_PATTERN to filter)
	@ ./scripts/integration-test.sh -run "TestRun"

.PHONY: integration-test-layers
integration-test-layers: ## Run TestLayers integration tests
	@ ./scripts/integration-test.sh -run "TestLayers"

.PHONY: integration-test-k8s
integration-test-k8s: ## Run TestK8s integration tests
	@ ./scripts/integration-test.sh -run "TestK8s"

.PHONY: integration-test-misc
integration-test-misc: ## Run the remaining integration tests
	$(eval RUN_ARG=$(shell ./scripts/misc-integration-test.sh))
	@ ./scripts/integration-test.sh -run "$(RUN_ARG)"

.PHONY: k8s-executor-build-push
k8s-executor-build-push:
	docker build ${BUILD_ARG} --build-arg=GOARCH=$(GOARCH) --build-arg=TARGETOS=linux -t $(REGISTRY)/executor:latest -f deploy/Dockerfile --target kaniko-executor .
	docker push $(REGISTRY)/executor:latest


.PHONY: images
images:
	docker build ${BUILD_ARG} --build-arg=TARGETARCH=$(GOARCH) --build-arg=TARGETOS=linux -t $(REGISTRY)/executor:latest -f deploy/Dockerfile --target kaniko-executor .
	docker build ${BUILD_ARG} --build-arg=TARGETARCH=$(GOARCH) --build-arg=TARGETOS=linux -t $(REGISTRY)/executor:debug -f deploy/Dockerfile --target kaniko-debug .
	docker build ${BUILD_ARG} --build-arg=TARGETARCH=$(GOARCH) --build-arg=TARGETOS=linux -t $(REGISTRY)/executor:slim -f deploy/Dockerfile --target kaniko-slim .
	docker build ${BUILD_ARG} --build-arg=TARGETARCH=$(GOARCH) --build-arg=TARGETOS=linux -t $(REGISTRY)/executor:alpine -f deploy/Dockerfile --target kaniko-alpine .
	docker build ${BUILD_ARG} --build-arg=TARGETARCH=$(GOARCH) --build-arg=TARGETOS=linux -t $(REGISTRY)/warmer:latest -f deploy/Dockerfile --target kaniko-warmer .

.PHONY: push
push:
	docker push $(REGISTRY)/executor:latest
	docker push $(REGISTRY)/executor:debug
	docker push $(REGISTRY)/executor:slim
	docker push $(REGISTRY)/executor:alpine
	docker push $(REGISTRY)/warmer:latest
