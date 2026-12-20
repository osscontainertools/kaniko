# Builds kaniko's executor and warmer and warms the Go build cache for the unit tests.
# Dependencies are vendored, so nothing beyond the base image and the lint tools is fetched.
FROM golang:1.27.5

COPY . /src
WORKDIR /src

RUN make out/executor out/warmer

# The unit tests need /kaniko. A failing test does not fail the image.
RUN mkdir -p /kaniko \
    && (make test || echo "WARNING: make test reported failures")
