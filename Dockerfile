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

RUN adduser -D -H appuser
WORKDIR /app
COPY --from=build /tmp/duel-masters/build/app .

ENV PORT=10000
ENV local_dev=false
EXPOSE 10000

USER appuser
CMD ["./app", "-open=false"]
