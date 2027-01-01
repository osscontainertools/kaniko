FROM alpine:3.24.3 AS ok
RUN echo ok > /ok

FROM ok AS ok-test
RUN test -f /ok

FROM alpine:3.24.3 AS bad
RUN echo bad > /bad

FROM bad AS bad-test
RUN echo "BAKE_TEST_TARGET_FAIL" && exit 1
