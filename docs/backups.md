# GitHub backups

The backup command saves changes in this project as Git commits, pushes the
current branch to `origin`, and verifies that the remote has the same commit.
It includes saved source files, new files, and deletions. Unsaved editor buffers
and files excluded by `.gitignore` are not backed up. Keep separate copies of any
private configuration you need to recover.

## First setup

Sign in to GitHub with `gh auth login --hostname github.com --git-protocol https --web`.
Create an empty private repository and connect it as `origin`. For example, from
this directory, `gh repo create global-browser --private --source=. --remote=origin`
creates a new repository in the signed-in account. If that name already exists,
inspect it before connecting; do not replace its history.

After confirming that `origin` is the correct repository, run:

```sh
git config backup.expectedRemote "$(git remote get-url --push origin)"
python3 scripts/backup.py
sh scripts/install-backup-timer.sh
```

The installer verifies a successful backup before enabling a Linux user timer.
Setup on another machine requires signing in again and configuring the remote.
Git configuration and timer activation are local; cloning this repository does
not automatically enable a timer.

## Check or stop backups

```sh
# Save and push immediately
python3 scripts/backup.py

# Check the next scheduled run and recent results
systemctl --user list-timers global-browser-backup.timer
journalctl --user -u global-browser-backup.service -n 20 --no-pager
cat .git/backup-last-success

# Stop automatic backups
systemctl --user disable --now global-browser-backup.timer
```

The timer runs about every five minutes while the user service manager is
running. Internet and GitHub authentication are required to push. Power loss,
logout, or loss of internet can leave recent changes only on the laptop; a later
run retries committed changes. Back up immediately before leaving the laptop.

Backups pause during merges, rebases, detached HEAD, or when changes are staged
for a manual commit. Commit or unstage those changes to resume. A diverged remote
branch also needs manual resolution. The script never automatically pulls,
merges, or force-pushes. It refuses a changed remote, tracked ignored files,
files larger than 50 MiB, and some recognizable credentials. These checks are
limited: keep secrets out of source files and review changes before publishing.

On a shared laptop, anyone using the same operating-system account may be able
to use its saved GitHub login. Stop the timer and run `gh auth logout --hostname
github.com` before handing the session to someone else; revoke the GitHub CLI
authorization from your GitHub account if you lose access to the laptop.
Signing out also stops GitHub backups until you sign in again.

## Recover on another computer

After signing in to GitHub there, clone your private repository:

```sh
gh repo clone YOUR_USERNAME/global-browser
cd global-browser
```

Only commits successfully pushed to GitHub will be available on that computer.

## Verify the backup script

Run `python3 scripts/test_backup.py`. The tests use temporary local repositories
to check uploads, retries after an unavailable remote, ignored private files,
credential detection, manual staging, and conflicting remote history.
