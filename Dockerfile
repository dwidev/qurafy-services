ARG GO_VERSION=1.27.0
FROM golang:${GO_VERSION}-alpine

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

CMD [ "go","run", "./cmd/api" ]
