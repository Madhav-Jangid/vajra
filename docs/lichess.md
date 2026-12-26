# Playing on Lichess

Vajra plays on Lichess through [lichess-bot](https://github.com/lichess-bot-devs/lichess-bot), the usual bridge between a Lichess bot account and a UCI engine. The scripts are for Windows. The bot is online only while it runs on your computer.

## Set up once

1. Install Python 3.11 or later, then open a new terminal:

   ```powershell
   winget install Python.Python.3.13
   ```

2. Signed in to Lichess as the bot account, [create a token](https://lichess.org/account/oauth/token/create) with only the scope "Play games with the bot API" (`bot:play`). Lichess shows it once. Treat it like a password: do not put it in a file of this repository.

3. In the Vajra folder:

   ```powershell
   powershell -ExecutionPolicy Bypass -File lichess\setup.ps1
   ```

   This puts lichess-bot in a folder next to Vajra, builds the engine into it and copies [the settings](../lichess/config.yml).

## Play

```powershell
powershell -ExecutionPolicy Bypass -File lichess\start.ps1
```

Paste the token when asked. Then challenge the bot from another account: standard chess, casual, with at least one minute on the clock. Bullet needs an increment. Ctrl+C stops the bot after the current game.

## Change

Edit `lichess/config.yml` and run `setup.ps1` again, which also updates the engine. Stop the bot first.

- **Rated games:** add `rated` under `challenge: modes`.
- **Games against other bots:** set `allow_matchmaking` to `true`.
- **Processor use:** lower `Threads` if the computer becomes slow.
