# Making a release

Every copy of LookyLook installs only what LookyLook's key has signed. GitHub signs, once the maintainer has pressed Approve.

That is convenient and has a price: someone who gets into the maintainer's GitHub account can approve a release too, and so reach every PC that presses Update. Protect the account with a passkey or two-factor sign-in.

## Once: the keys

On your own computer, with Go 1.24 or newer:

```
cd tools/release
go run . key ../../lookylook.key
go run . key ../../lookylook-spare.key
```

Each asks for a passphrase and prints a public key. Put both public keys, separated by a comma, in `updateKeys` in `internal/update/update.go`, and the repository's address in `updateFrom`.

Move the spare key off this computer, for example onto a USB stick in a drawer. Keep a copy of the first one and write both passphrases down somewhere safe. If both keys are lost, nobody can be updated any more: everyone has to download by hand.

The spare is for the day the first key gets out. Sign a version with it by hand (`go run . sign`, then add `update.json` and `update.json.sig` to the release) that has a new key in `updateKeys` instead of the old one.

## Once: GitHub

In the repository's Settings, Environments, make one called `release`:

- **Required reviewers:** the maintainer.
- **Deployment branches and tags:** Selected branches, and only `main`.
- **Environment secrets:** `LOOKYLOOK_KEY` is the whole text of `lookylook.key`, and `LOOKYLOOK_PASSPHRASE` its passphrase.

GitHub hands these to no other branch, no pull request and no fork. The Release workflow stops at the start if the reviewer or the branch rule is missing.

## Each time

1. Raise `Version` in `internal/model/version.go` and check that the previous version can still read the recordings.
2. Write what changed in `docs/changes/`, in a file named after the version, such as `0.6.2.md`. It starts with a short list, which LookyLook shows beside Update. The whole text goes on the release page.
3. On GitHub, open Actions, Release, and press Run workflow. GitHub tests the main branch, builds `LookyLook.exe` and leaves a draft release.
4. Try the draft. `./build.sh` on the same commit, with the same Go version, gives an identical file.
5. Open the run again and press Review deployments, `release`, Approve and deploy. GitHub signs the draft, publishes it as the latest release and reads it back.

Until step 5 no copy of LookyLook sees anything. A run that isn't approved can be rejected or cancelled; the next one replaces its draft. Turn on immutable releases in the repository's settings, so that published files can't be swapped.
