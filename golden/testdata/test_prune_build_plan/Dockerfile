FROM registry.example.com/base:1 AS base
RUN echo base > /base
RUN echo a > /a

FROM registry.example.com/base:1 AS shared_consumer
RUN echo base > /base

FROM base AS sibling
RUN echo sibling > /sibling

FROM base AS final
COPY --from=base /a /a_copy
COPY --from=registry.example.com/ext:1 /ext /ext
COPY --link <<EOF /linked
hello
EOF
RUN echo final > /final
