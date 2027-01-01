FROM base.example.com/alpine:latest AS builder
RUN echo built > /artifact

FROM base.example.com/alpine:latest AS app
COPY --from=builder /artifact /artifact
RUN echo app > /app

FROM base.example.com/tools:latest AS test-tools
RUN echo check > /check

FROM app AS test
COPY --from=test-tools /check /check
RUN /check /app
