FROM busybox:1.38 AS ok
RUN echo ok > /ok

FROM scratch AS bad
COPY missing.txt /missing.txt
