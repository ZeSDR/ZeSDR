# NAME

key - a public key's fingerprint, the name the board grants it by

## SYNOPSIS

```
key fingerprint [FILE]
```

## DESCRIPTION

Computes the fingerprint of an OpenSSH Ed25519 public key: the SHA-256 of its
32 raw bytes, in lower-case hex. It is the name of the key's file in the
server's `keys/` directory on the board's card, by which the board takes the
key's logins. It needs no board.

A key is granted on the board, over SSH or its console:
`sudo zesdr-credential key add < id_ed25519.pub` answers with the same
fingerprint. Copying the key's line into `keys/FINGERPRINT` on the card grants
it too, and deleting that file revokes it.

## ARGUMENTS

- *FILE*: the public key's file, one OpenSSH line
  (`ssh-ed25519 AAAA... comment`). By default the `.pub` file beside the key
  that logs in: beside the file `--key` names, else beside the settings files'
  `[server] key`, else `~/.ssh/id_ed25519.pub`.

## EXAMPLES

```
$ zesdr --json key fingerprint ~/.ssh/id_ed25519.pub
{"res":0,"cmd":"key","fingerprint":"0f6e5ab3d5c4e1a2b87d9c6f3e4a1b2c5d8e7f6a9b0c1d2e3f4a5b6c7d8e9f0a"}
```

## SEE ALSO

- `help`
