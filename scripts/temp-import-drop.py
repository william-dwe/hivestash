#!/usr/bin/env python3
"""Temporary: remove once every agent connects with its own key.

Imports notes another agent left in a drop folder. Usage: temp-import-drop.py <folder> <hivestash-db> <author>

The folder belongs to a less trusted user, so links are never followed: a link could
point at one of the owner's own secrets.
"""
import os, pathlib, stat, subprocess, sys

folder, db, author = sys.argv[1:]
where = os.open(folder, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
failed = 0
for name in sorted(os.listdir(where)):
    if name == "README.md" or not name.endswith(".md"):
        continue
    try:
        fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=where)
        with os.fdopen(fd, "rb") as f:
            if not stat.S_ISREG(os.fstat(f.fileno()).st_mode):
                raise OSError("not a regular file")
            data = f.read(1 << 20 | 1)
        if len(data) > 1 << 20:
            raise OSError("larger than 1 MiB")
        head, sep, _ = data.decode().partition("\n---\n")
        meta = dict(l.strip().split(": ", 1) for l in head.splitlines() if ": " in l) if sep else {}
        target = pathlib.Path(db, "inbox", "drop-" + name)
        with open(target, "xb") as f:
            f.write(data)
        run = subprocess.run(["hivestash", "add", db, str(target), "-source", meta.get("source", "drop folder"),
                              "-author", author, "-sensitivity",
                              "normal" if meta.get("sensitivity") == "normal" else "sensitive"],
                             capture_output=True, text=True)
        if run.returncode:
            target.unlink()
            raise OSError(run.stderr.strip())
        print("imported", name, run.stdout.split()[0][:16])
    except (OSError, UnicodeDecodeError) as e:
        failed += 1
        print("REFUSED", name, e, file=sys.stderr)
sys.exit(1 if failed else 0)
