FROM golang:1.27-alpine

WORKDIR /app

RUN go install github.com/air-verse/air@v1.61.7
RUN go install github.com/pressly/goose/v3/cmd/goose@latest

COPY go.mod go.su[m] ./

RUN go mod download

CMD ["air", "--build.cmd", "go build -o tmp/main ./cmd/api", "--build.bin", "./tmp/main"]