# Working on LookyLook

One Go program without outside libraries. It records, stores, judges, and serves its own page on `127.0.0.1:47811`, shown in a window of its own.

## Start here

You need Go 1.23 or newer. You don't need Windows for most of it: on Linux or a Mac, the same program runs with scripted data.

```
go run ./cmd/lookylook -hours 3   # the demo; open the link it prints
go test ./...                     # replays scripted lag through the detector and checks each verdict
./build.sh                        # LookyLook.exe, from any system
```

On Windows, `LookyLook.exe -demo` shows the demo, and `-portable` runs the real thing without installing it.

## Before you change something

| Read | For |
|---|---|
| [Code rules](docs/development/code-rules.md) | What a change has to respect: no libraries, plain words, orange only for lag, nothing sent without being asked |
| [Architecture](docs/development/architecture.md) | Where things are, and what each file does |
| [How to add things](docs/development/how-to-add.md) | The steps for a reading, a lane, a panel, a flag, a suggestion or a style |
| [Limits and pitfalls](docs/development/limits.md) | What already went wrong once |

[Build and test](docs/development/build-and-test.md) has every test and script, and the [Development section](docs/development/README.md) lists the rest. If your change alters what a page there says, change that page too.

## Written with Claude

Claude, Anthropic's AI model, wrote nearly all of this code, and commits it wrote say so. Changes made with AI are welcome on the same terms as any other: you have read it, you have run it, and you can explain it. Say in the pull request which parts were generated and what you tested on.

## Licence

LookyLook is under the GNU General Public License, version 3 or later. By sending a change you agree that it is published under the same licence, and that you have the right to do so.
