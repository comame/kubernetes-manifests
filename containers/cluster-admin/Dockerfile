FROM golang:latest AS builder

COPY . /workspace
WORKDIR /workspace

RUN go build -o out .

FROM gcr.io/distroless/cc-debian13:nonroot

COPY --from=builder --chown=nonroot:nonroot /workspace/out /home/nonroot/out

CMD ["/home/nonroot/out"]
