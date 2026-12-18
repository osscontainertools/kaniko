FROM registry.example.com/busybox:latest AS base
ENV FOO=bar
ARG FOO=arg
ONBUILD RUN echo onbuild > /onbuild
RUN echo base > /base

FROM base AS plain
RUN echo child > /child

FROM --reset=onbuild,env base AS reset
RUN echo child > /child

FROM reset AS final
COPY --from=plain /child /plain
RUN echo final > /final
