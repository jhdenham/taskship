# Shared server (planned v0.2)

Taskship will support an optional server, which you run yourself on a machine that stays on, such as a home server. Projects on the server are shared by all your machines, so an agent running on one machine and you on another work from the same tasks. A private network such as Tailscale can restrict access.

Each project either stays local-only on one machine, as today, or lives on the server. Local-only projects never need a server.

## Running agents on another machine

The server makes it easy to run agents somewhere other than your laptop. Open a terminal on the other machine (for example over SSH), and run Taskship there as usual:

```sh
taskship run PROJ-42
```

Before launching, `run` fetches the latest version of the project from the server, so the agent sees tasks you added a minute ago on your laptop. If the server can't be reached, Taskship says how old that machine's copy is and asks before launching anyway.

Taskship doesn't keep agents running after you disconnect. To close your laptop while agents keep working, start them inside a terminal multiplexer such as tmux or screen on the other machine. Comments, status changes and follow-up tasks the agents make sync to the server as they happen, and appear on your laptop when you open it.

## Choosing projects for each machine

Each machine keeps copies of only the server projects you choose for it. A machine that only runs agents on one project needs only that project. Each copy is complete: every task, including done and archived ones, with its comments, notes, labels and runs, so agents can look for related and duplicate work.

## Working offline

Every machine keeps working when the server can't be reached, whether Tailscale is down, the server is off or you have no network. You can still add, edit and comment on tasks, and agents can too. Changes sync when the server is back.

## Versions and upgrades

You won't have to upgrade your machines and the server together, or in a set order. A newer `taskship` syncs with an older server, and the other way around:

- A server keeps the fields an older `taskship` doesn't know about. Syncing from an older machine never clears them.
- From v0.3, the first release that can be newer than its server: if a newer `taskship` has fields the server doesn't support yet, they stay on that machine and sync once the server is upgraded. Everything else syncs as usual.
- When a version is too old to sync at all, Taskship says which version you need and keeps working locally until you upgrade.

Upgrading the server first is still a good habit. Before the server updates its database, it saves a copy, so you can go back to the older version by restoring that copy.
