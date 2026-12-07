FROM node:22-alpine AS web

WORKDIR /src
ARG VITE_CARD_IMAGE_BASE
COPY packages ./packages
COPY web ./web
COPY images ./images

RUN cd packages/duel-interface \
    && npm ci --no-fund --no-audit \
    && npm run build

RUN cd web \
    && npm ci --no-fund --no-audit \
    && npm run build

FROM golang:1.26-alpine AS build

WORKDIR /tmp/duel-masters
COPY ./sim .

# Embed the production browser app and card catalog into the server binary.
COPY --from=web /src/web/dist ./api/webdist


RUN go mod download \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ./build/app ./cmd/duel-masters

FROM alpine:3

LABEL org.opencontainers.image.title="Duel Masters Online V1.0 BETA" \
      org.opencontainers.image.version="1.0.0-beta.1"

RUN adduser -D -H appuser
WORKDIR /app
COPY --from=build /tmp/duel-masters/build/app .

ENV PORT=10000
ENV local_dev=false
ENV APP_ENV=production
ENV TRUST_PROXY=true
ENV GOMEMLIMIT=384MiB
EXPOSE 10000

USER appuser
CMD ["./app", "-open=false"]
