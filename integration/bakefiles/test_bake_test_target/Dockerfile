FROM alpine:3.24.3 AS app
ARG TARGETSTAGE
ENV APP_ROLE=api
RUN echo "app:${TARGETSTAGE}" > /app

FROM app AS app-test
RUN test "$(cat /app)" = "app:app" && test "$APP_ROLE" = "api" && echo "BAKE_APP_TEST_PASSED" && echo dirty > /app && touch /app_test_only

FROM alpine:3.24.3 AS worker
ARG TARGETSTAGE
RUN echo "worker:${TARGETSTAGE}" > /worker

FROM worker AS worker-test
RUN test "$(cat /worker)" = "worker:worker" && echo "BAKE_WORKER_TEST_PASSED" && touch /worker_test_only
