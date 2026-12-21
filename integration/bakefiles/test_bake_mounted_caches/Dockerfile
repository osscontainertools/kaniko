FROM busybox:1.38 AS first
RUN --mount=type=cache,id=bake_mounted,target=/cache-data sh -c 'echo marker > /cache-data/marker'

FROM busybox:1.38 AS second
RUN --mount=type=cache,id=bake_mounted,target=/cache-data test "$(cat /cache-data/marker)" = marker
