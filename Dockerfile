# The control plane. Base images are pinned by digest; REGISTRY lets a
# self-hoster build from a mirror.
ARG REGISTRY=docker.io/library

FROM ${REGISTRY}/golang:1.24-bookworm@sha256:1a6d4452c65dea36aac2e2d606b01b4a029ec90cc1ae53890540ce6173ea77ac AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY driver ./driver
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /nulldevice ./cmd/nulldevice

# The Linux driver shells out to the docker CLI, so the runtime image is
# the official CLI image.
FROM ${REGISTRY}/docker:29-cli@sha256:eade43d42d61395f3378ab33afb671f8f31cdc1429a525341911346348173c35
COPY --from=build /nulldevice /usr/local/bin/nulldevice
ENV NULLDEVICE_LISTEN=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["nulldevice"]
CMD ["serve"]
