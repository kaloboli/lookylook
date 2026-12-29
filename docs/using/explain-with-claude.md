[Documentation](../README.md) › [Using LookyLook](README.md)

# Explain with Claude

Select a stretch of the timeline and choose **Explain with Claude**, or press E. LookyLook writes that part of the recording out as text, which you can read before anything is sent.

The same question can be asked about a program, a flag, a Windows log entry or a device, from its right-click menu.

## Two ways to get an answer

|  | Claude app (default) | API key |
| --- | --- | --- |
| Setup | None | Paste a key in Settings, Claude |
| Where the answer appears | In the Claude app, after you press send there | Inside LookyLook |
| Follow-up questions | In that chat | In LookyLook, with the cost shown |
| Times in the answer | Plain text | Click one to jump to that second |

Without the Claude app, the text can be copied and pasted anywhere.

## Models

With a key you can pick Sonnet 5.6 (the default), Opus 5.6 or Haiku 5.5. Billing goes to your own Anthropic account.

## What is taken out first

- user names, the PC's name, network addresses, mail addresses and account ids, always
- websites, unless you tick them
- names of devices at home: Claude gets their kind and maker only, and phones and laptops are only counted

The key is encrypted for your Windows account and goes only to `api.anthropic.com`.

## Limits

| What | Limit |
| --- | --- |
| Length of a question | 600 characters |
| Stretch in one question | 40 days |
| Conversations kept | The last 80 |
| Recordings handed to the Claude app | The last 20 files |

> Answers inside LookyLook have been tested only against a stand-in for the Claude API, never with a real key. The first real question is the first real test.
