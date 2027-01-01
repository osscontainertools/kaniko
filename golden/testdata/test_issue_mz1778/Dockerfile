FROM registry.example.com/base:1 AS base
RUN echo a > /a

FROM base AS sibling
RUN echo sibling

FROM base AS final
COPY --from=base /a /a_copy
COPY --from=registry.example.com/ext:1 /ext /ext
RUN --mount=type=bind,from=registry.example.com/tools:1,target=/tools /tools/check
RUN echo uncached
