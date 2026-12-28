FROM alpine:3.24.3 AS first
# The nested volume keeps /vol itself from being removed wholesale between targets
VOLUME /vol /vol/sub
RUN mkdir -p /vol && echo leak > /vol/leak

FROM alpine:3.24.3 AS second
RUN test ! -e /vol/leak
