# Inferred cross-stage cache pointers require rolling cache keys so raw keys are never pushed.
FROM registry.example.com/base:latest AS builder
RUN echo build > /out

FROM registry.example.com/base:latest
COPY --from=builder /out /out
