# mz1658: b repeats a's first RUN on the same base, so it shares a's key. The
# --link copies follow a different RUN in each stage and still share one key.
FROM busybox@sha256:fd8d9aa63ba2f0982b5304e1ee8d3b90a210bc1ffb5314d980eb6962f1a9715d AS a
RUN echo shared > /shared
RUN echo a > /out
COPY --link <<EOF /link
hello
EOF

FROM busybox@sha256:fd8d9aa63ba2f0982b5304e1ee8d3b90a210bc1ffb5314d980eb6962f1a9715d AS b
RUN echo shared > /shared
RUN echo b > /out
COPY --link <<EOF /link
hello
EOF

FROM busybox@sha256:fd8d9aa63ba2f0982b5304e1ee8d3b90a210bc1ffb5314d980eb6962f1a9715d
COPY --from=a /out /a
COPY --from=b /out /b
