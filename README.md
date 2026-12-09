# The Realms

The Realms is a persistent multiplayer fantasy door game for BBSes.
[Game design](DESIGN.md) and the [world service specification](SERVICE.md)
describe the planned game and deployment.

## Run a world worker

Build the Go CLI and start one worker under the board's service account. Use a
stable world ID for each installed world. Keep the SQLite database on local
disk. The worker creates the socket directory as needed, with access restricted
to the service account.

```sh
go build -o therealms ./cmd/therealms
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

The [world client package](world/client.go) connects trusted adapters under the
same OS account to the worker. An adapter is responsible for validating BBS
ownership, ruler and board day before assigning a command scope. The initial
movement transaction persists a scoped receipt and an event together with the
debit. Retry with the same command ID and payload to recover the original
receipt, including after a restart. An attempt to reuse the same ID with
different arguments returns a conflict.
