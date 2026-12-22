FROM golang:1.24-bookworm AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /nidhogg-api ./cmd/server

FROM rust:1.85-bookworm AS rust-toolchain
RUN rustup target add x86_64-pc-windows-msvc

FROM debian:bookworm-slim
COPY --from=rust-toolchain /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
RUN sed -i 's|http://deb.debian.org|https://deb.debian.org|g' /etc/apt/sources.list.d/debian.sources \
    && apt-get update && apt-get install -y --no-install-recommends ca-certificates bash wine wine64 \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 101 nidhogg && useradd --uid 100 --gid 101 --create-home nidhogg
WORKDIR /app
COPY --from=builder /nidhogg-api /usr/local/bin/nidhogg-api
COPY --from=rust-toolchain /usr/local/cargo /usr/local/cargo
COPY --from=rust-toolchain /usr/local/rustup /usr/local/rustup
ENV PATH="/usr/local/cargo/bin:${PATH}" RUSTUP_HOME=/usr/local/rustup CARGO_HOME=/home/nidhogg/.cargo HOME=/home/nidhogg
RUN mkdir -p /data /home/nidhogg/.cargo && chown -R nidhogg:nidhogg /data /home/nidhogg
USER nidhogg
EXPOSE 8080
CMD ["nidhogg-api"]
