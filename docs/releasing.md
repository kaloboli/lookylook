# Making a release

Every copy of LookyLook installs only what the maker's key has signed. The private key never goes on GitHub, so someone who gets into the account still can't reach anyone's PC.

## Once: the keys

On your own computer, with Go 1.24 or newer:

```
cd tools/release
go run . key ../../lookylook.key
go run . key ../../lookylook-spare.key
```

Each asks for a passphrase and prints a public key. Put both public keys, separated by a comma, in `updateKeys` in `internal/update/update.go`, and the repository's address in `updateFrom`.

Move the spare key off this computer, for example onto a USB stick in a drawer. Keep a copy of the first one and write both passphrases down somewhere safe. If both keys are lost, nobody can be updated any more: everyone has to download by hand.

## Each time

1. Raise `Version` in `internal/model/version.go` and check that the previous version can still read the recordings.
2. On GitHub, open Actions, Release, and press Run workflow. GitHub tests the main branch, builds `LookyLook.exe`, and leaves a draft release named after the version.
3. Download `LookyLook.exe` from the draft. Build it yourself with `./build.sh` from the same commit and the same Go version, and compare the two files: they should be identical.
4. Write what changed in a file named after the version, such as `notes-0.5.7.txt`, one short line each. With the version in the name, the notes of an earlier release can't be signed again by mistake. Then sign:
   ```
   cd tools/release
   go run . sign ../../lookylook.key ../../LookyLook.exe 0.5.7 ../../notes-0.5.7.txt
   ```
5. Add `update.json` and `update.json.sig` to the draft, then publish it as the latest release. Publishing creates the tag.

Until step 5 no copy of LookyLook sees anything. Turn on immutable releases in the repository's settings, so that published files can't be swapped.
