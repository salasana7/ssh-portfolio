FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /ssh-portfolio .

FROM alpine:3.19
RUN apk add --no-cache ca-certificates && mkdir -p /data/.ssh
COPY --from=build /ssh-portfolio /ssh-portfolio
EXPOSE 2222
ENV PORT=2222
CMD ["/ssh-portfolio"]
