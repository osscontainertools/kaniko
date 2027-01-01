FROM base.example.com/alpine:latest AS app
RUN echo app > /app

FROM base.example.com/tools:latest AS test-tools
RUN echo check > /check

FROM app AS app-test
COPY --from=test-tools /check /check
RUN /check /app

FROM base.example.com/alpine:latest AS worker
RUN echo worker > /worker

FROM worker AS worker-test
RUN test -f /worker
