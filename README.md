# servwatch

Is the server up, are the workers running, what is on that port, and are there new errors?
servwatch answers from an icon in your Ubuntu top bar.

- **On each server:** a small agent that only reads. It has no open port and sends nothing out.
- **On your desktop:** a top bar icon that reads each server over your own SSH login.

| Icon | Meaning |
|---|---|
| Green | All good |
| Yellow | Something needs a look |
| Red | Something is down, or a server can't be reached |

## Install

On your Ubuntu desktop:

    curl -fsSL https://github.com/potato-lulw/servwatch/releases/latest/download/install.sh | sudo sh -s desktop

On each server:

    curl -fsSL https://github.com/potato-lulw/servwatch/releases/latest/download/install.sh | sudo sh -s server
    sudo servwatch setup

To build the packages yourself (needs Go and `dpkg-deb`): `scripts/build.sh`, or `scripts/build.sh arm64`.

Click the icon in the top bar, choose **Open dashboard**, then **Add server**. A server is a
name from `~/.ssh/config`, or `user@address`. The login must work with a key, and you must
have connected to the server once before.

The list is kept in `~/.config/servwatch/servers.json`.

The dashboard is served by the app itself, on this computer only, and needs a key that
changes at every start. With Chrome or Chromium it opens as its own window.

## What it collects

Run `sudo servwatch show` on a server to see all of it.

| Data | Where it comes from |
|---|---|
| Last restart, CPU, memory, disk | `/proc` and the disk at `/` |
| Open ports and their programs | `/proc/net/tcp` and `/proc/<pid>` |
| delayed_job workers | The process list and `tmp/pids` |
| Failed and waiting jobs | Counts from the `delayed_jobs` table (PostgreSQL) |
| Errors in the last hour | New lines in the logs you choose |

Only the latest report is kept, in `/run/servwatch/report.json`.

Error messages are shortened, and numbers, IDs, email addresses and quoted text are removed.
Other private text in an error message can still appear.

## What it is allowed to do

- It runs as its own user, and systemd makes the disk read-only for it.
- systemd blocks it from connecting to other machines, unless your database is on one.
- Database counts run in a read-only transaction. Use a read-only login anyway.
- Naming the program on each port needs `CAP_SYS_PTRACE` and `CAP_DAC_READ_SEARCH`, which
  would also let it read any file. Setup asks first, and the default is no.

## Logs in private folders

If the service can't reach a log, such as one under `/root`, setup offers to show it the log's
folder through systemd (`BindReadOnlyPaths`). No file permissions change. The service can then
read the files in that folder that everyone on the server may read.

## Remove

    sudo apt purge servwatch

Any group you added your own user to stays.

## Develop

    go test ./...

Pushing a tag such as `v0.2.0` makes GitHub build the packages and publish a release.
