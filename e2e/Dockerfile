FROM golang:1.27.4-bookworm
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /usr/local/bin/ ./cmd/...
ENTRYPOINT ["orbitd"]
