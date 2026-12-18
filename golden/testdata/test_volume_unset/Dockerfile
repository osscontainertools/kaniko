FROM a.example.com/busybox:latest AS base
VOLUME /keep /drop

FROM base
VOLUME --unset /drop
RUN echo ok > /ok
