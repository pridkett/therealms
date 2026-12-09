# The Realms

The Realms is a persistent multiplayer fantasy door game for BBSes.
[Game design](DESIGN.md) and the [world service specification](SERVICE.md)
describe the planned game and deployment.

## Run a world worker

Build the Go CLI with Git access to `github.com/pridkett/doorgames-common`.
Start one worker under the board's service account. Use a stable world ID for
each installed world. Keep the SQLite database on local
disk. The worker creates the socket directory as needed, with access restricted
to the service account.

```sh
GOWORK=off GOPRIVATE='github.com/pridkett/*' go build -o therealms ./cmd/therealms
./therealms serve --world-id westgate --db ./westgate/world.sqlite --socket ./westgate/run/worker.sock
```

In another terminal, check the running worker with the same world ID and socket.

```sh
./therealms status --world-id westgate --socket ./westgate/run/worker.sock
```

The worker remains available between callers. It runs in the foreground for
supervision and handles SIGTERM. A restarted worker recovers its prior SQLite
state and reclaims its stale socket. Use the same database and world ID on
subsequent runs.

The first startup saves the board's rollover settings. Rollover defaults to
midnight in Renegade's board timezone, or midnight UTC on a standalone world.
Pass `--board-zone America/New_York --board-reset 02:00` to establish a
different local reset. Subsequent launches use the saved settings when the
flags are omitted.

## Open the graphical door

Use the same world ID and socket from a Kitty-capable terminal.

```sh
./therealms door --world-id westgate --socket ./westgate/run/worker.sock
```

Renegade supplies the caller's verified graphics capability at launch. The
standalone command verifies the terminal directly. On the connection screen,
press Enter or Escape or click **Return to BBS** to leave. The screen shows the
installed world's connection status alongside the Westgate pump-house
illustration. An unsupported terminal returns to the BBS before connecting to
the world.

## Worker client API

The [world client package](world/client.go) connects trusted adapters under the
same OS account to the worker. After verifying the BBS account and ruler, the
adapter opens a session and uses the worker-issued scope for snapshots and
commands. The worker pins the allowance day until that session ends. On
reconnect it assigns the board day then in effect.

Movement persists a scoped receipt and an event together with the debit. Retry
with the same command ID and payload to recover the original receipt, including
after a restart or rollover. Reusing the ID with different arguments returns a
conflict. Expedition time advances through its own commands. The worker
publishes scheduled campaign effects through a durable event cursor, including
while no callers are connected.
