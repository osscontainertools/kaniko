FROM alpine@sha256:28bd5fe8b56d1bd048e5babf5b10710ebe0bae67db86916198a6eec434943f8b AS base
ARG VARIANT
RUN install ${VARIANT}

FROM alpine@sha256:28bd5fe8b56d1bd048e5babf5b10710ebe0bae67db86916198a6eec434943f8b AS app
VOLUME /data
COPY --from=0 /bin /copied
RUN --mount=type=bind,from=0,source=/bin,target=/mnt build ${TARGETSTAGE}
