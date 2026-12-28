# Decisions

Nine records say what holds today, why, and what was rejected. Each one is in
force. A record changes when the decision changes, and git keeps the earlier
text. A decision that is not taken yet is under "Still open" in its record.

* [ADR 0003: The board is the team's, and so are its
  settings](0003-ownership-and-settings.md) - what belongs in git-board, the
  committed file, your own git config
* [ADR 0002: Storage](0002-storage.md) - packs, datastores, the view,
  attachments, numbers, labels, deletes, names
* [ADR 0008: Sync with the forges](0008-sync-and-mirrors.md) - one truth and
  many mirrors, conflicts, privacy, the question before a send
* [ADR 0010: Access, identity and signing](0010-access-and-identity.md) -
  tokens, the local server, the hosted board, signatures and passkeys
* [ADR 0006: One binary in layers, tested on real
  repositories](0006-one-binary-in-layers.md) - the build, the layers, git,
  the contract, tests, licences
* [ADR 0023: The web page](0023-web-page.md) - the page's copy of the board,
  traces, one place for each thing, the inbox
* [ADR 0024: Releases](0024-releases.md) - levels, the record, steps that
  check first, proof
* [ADR 0026: Home reads many repositories, and changes none of
  yours](0026-home.md) - what the page over many repositories may do
* [ADR 0001: Proof, the development cycle and security
  findings](0001-proof-cycle-and-findings.md) - signed results, the opt-in
  cycle, findings kept in the clone

# Earlier numbers

The records keep their numbers, so the list has gaps. A commit, an issue or an
older git-board can name one of these:

| Earlier record | Now in |
|---|---|
| 0004 operation logs | [0002](0002-storage.md), section 9 |
| 0005 the core is a library | [0006](0006-one-binary-in-layers.md), section 2 |
| 0007 every field is a label | [0002](0002-storage.md), section 10. On a forge: [0008](0008-sync-and-mirrors.md), section 5 |
| 0009 a disposable index | [0002](0002-storage.md), section 6 |
| 0011 shared settings | [0003](0003-ownership-and-settings.md), sections 4 to 6 |
| 0012 one Go binary | [0006](0006-one-binary-in-layers.md), section 1 |
| 0013 a local server without login | [0010](0010-access-and-identity.md), sections 2 to 4 |
| 0014 hermetic tests | [0006](0006-one-binary-in-layers.md), sections 5 and 6 |
| 0015 attachments on S3 | [0002](0002-storage.md), section 7 |
| 0016 project numbers | [0002](0002-storage.md), section 8 |
| 0017 licences and dependencies | [0006](0006-one-binary-in-layers.md), section 7 |
| 0018 you own your issues | [0003](0003-ownership-and-settings.md), section 1. The switch: [0001](0001-proof-cycle-and-findings.md), section 10 |
| 0019 a delete is a tombstone | [0002](0002-storage.md), section 11 |
| 0020 the core in layers | [0006](0006-one-binary-in-layers.md), section 2 |
| 0021 v2, the same data | [0006](0006-one-binary-in-layers.md), section 4 |
| 0022 one truth, many mirrors | [0008](0008-sync-and-mirrors.md), sections 1, 5 and 6 |
| 0025 security findings | [0001](0001-proof-cycle-and-findings.md), section 12 |

# Writing a record

First look for the record that has the topic, and change it there. A new topic
gets the next free number, 0027. Say what holds, why, what it costs, what is
not tested and what was rejected. Name the prior art that you looked at, and
credit what you keep. Plans and step lists go in the issue, not here.
