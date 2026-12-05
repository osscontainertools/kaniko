FROM alpine:3.24.3 AS app
ARG VARIANT
RUN echo "$VARIANT" > /variant

FROM alpine:3.24.3 AS tools
RUN echo tools > /tools
