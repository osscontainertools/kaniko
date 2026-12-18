FROM registry.example.com/busybox:latest AS base
ENV FOO=bar
ARG FOO=arg
ONBUILD RUN echo onbuild > /onbuild
RUN echo base > /base

FROM base AS plain
RUN echo child > /child

FROM --reset=onbuild,env base AS reset
RUN echo child > /child

FROM registry.example.com/busybox:latest AS user
USER 1000
WORKDIR /app
RUN echo user > /tmp/user

FROM user AS asuser
RUN touch /tmp/child

FROM --reset=user,workdir user AS asroot
RUN touch /tmp/child

FROM reset AS final
COPY --from=plain /child /plain
COPY --from=asuser /tmp/child /asuser
COPY --from=asroot /tmp/child /asroot
RUN echo final > /final
