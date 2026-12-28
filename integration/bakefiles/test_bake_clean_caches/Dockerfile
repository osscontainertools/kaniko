FROM busybox:1.38 AS first
RUN --mount=type=cache,id=bake_isolation,target=/cache-data sh -c 'echo marker > /cache-data/marker'

FROM busybox:1.38 AS second
RUN --mount=type=cache,id=bake_isolation,target=/cache-data test ! -e /cache-data/marker
