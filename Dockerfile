FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /Minecraft-Server-Proxy ./cmd/msp

FROM scratch
WORKDIR /data
COPY --from=build /Minecraft-Server-Proxy /
EXPOSE 25565
ENTRYPOINT ["/Minecraft-Server-Proxy"]
