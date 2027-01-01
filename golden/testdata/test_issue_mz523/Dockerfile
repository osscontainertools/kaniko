FROM debian:12.10 AS base
RUN touch base

FROM base AS meta
ENV META=1

FROM base AS one
RUN touch one

FROM base AS two
RUN touch two

FROM meta AS three
RUN touch three

FROM meta AS final
COPY --from=one one one
COPY --from=two two two
COPY --from=three three three
