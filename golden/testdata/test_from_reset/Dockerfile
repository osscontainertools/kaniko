FROM registry.example.com/busybox:latest AS base
ENV FOO=bar
ONBUILD RUN echo onbuild > /onbuild
RUN echo base > /base

FROM --reset=onbuild,env base AS reset-child
RUN echo child > /child

FROM reset-child AS final
RUN echo final > /final
