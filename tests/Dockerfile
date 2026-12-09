FROM golang:1.26-alpine
RUN apk add --no-cache git docker-cli postgresql18-client openssh-client build-base cmd:flock coreutils findutils
WORKDIR /src
CMD ["go", "test", "./..."]
