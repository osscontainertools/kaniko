# Copyright 2026 OSS Container Tools All rights reserved.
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

FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a

RUN apt-get update \
    && apt-get install -y --no-install-recommends bash-completion bzip2 openssl xz-utils zstd \
    && rm -rf /var/lib/apt/lists/* \
    && echo '. /usr/share/bash-completion/bash_completion' >> /etc/bash.bashrc

# gopls builds only against its own golang.org/x/tools, which golangci-lint in the tools module overrides.
RUN --mount=type=cache,target=/root/.cache/go-build \
    go install golang.org/x/tools/gopls@v0.24.0

COPY go.mod go.sum /tools/
RUN --mount=type=cache,target=/root/.cache/go-build \
    go -C /tools install github.com/go-delve/delve/cmd/dlv

RUN export GOFLAGS="-mod=vendor -buildvcs=false -trimpath" \
    && go -C /tools tool -n golangci-lint \
    && cp "$(go -C /tools tool -n diffoci)" /go/bin/
