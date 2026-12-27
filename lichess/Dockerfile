# The Lichess bot as a container. Build it from the root of the repository:
#   docker build -f lichess/Dockerfile -t vajra-bot .
# It needs the token in the environment variable LICHESS_BOT_TOKEN.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod ./
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -o /vajra ./cmd/uci
RUN git clone --depth 1 https://github.com/lichess-bot-devs/lichess-bot.git /bot

FROM python:3.13-slim
WORKDIR /bot
COPY --from=build /bot ./
RUN pip install --no-cache-dir -r requirements.txt
COPY --from=build /vajra engines/vajra
COPY lichess/config.yml config.yml

# The settings are made for a desktop computer. Set these for a larger server.
ARG THREADS=1
ARG HASH=128
RUN sed -i -e 's/name: "vajra.exe"/name: "vajra"/' \
      -e "s/Threads: .*/Threads: $THREADS/" \
      -e "s/Hash: .*/Hash: $HASH/" config.yml \
  && useradd --system bot && chown -R bot /bot
USER bot

CMD ["python", "-u", "lichess-bot.py", "--disable_auto_logging"]
