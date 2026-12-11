#!/usr/bin/env python3
"""Edit private named MCP routes without storing credentials in the repository."""

import argparse
import fcntl
import ipaddress
import json
import os
from pathlib import Path
import re
import sys
import tempfile
from urllib.parse import urlsplit

NAME = re.compile(r"[a-z0-9][a-z0-9_-]{0,63}\Z")


def validate(name, url):
    if not NAME.fullmatch(name):
        raise ValueError("Use a 1-64 character lowercase route name: letters, digits, hyphens, underscores.")
    target = urlsplit(url)
    if (target.scheme != "https" or not target.hostname or target.username is not None
            or target.password is not None or target.fragment):
        raise ValueError("Target must be an HTTPS URL without credentials or a fragment.")
    target.port  # Validate malformed port syntax before writing anything.
    host = target.hostname.lower().rstrip(".")
    try:
        loopback = ipaddress.ip_address(host).is_loopback
    except ValueError:
        loopback = False
    if loopback or host == "localhost" or host.endswith(".localhost"):
        raise ValueError("Target must not point to loopback.")


def edit(path, action, name, url=None):
    if not NAME.fullmatch(name):
        raise ValueError("Invalid route name.")
    if action == "add":
        validate(name, url)
    path = path.resolve(strict=True)  # Preserve the user's private-config symlink.
    with path.with_name(path.name + ".mcp.lock").open("a") as lock:
        os.chmod(lock.name, 0o600)
        fcntl.flock(lock, fcntl.LOCK_EX)
        original = path.read_bytes()
        data = json.loads(original)
        if not isinstance(data, dict) or not isinstance(data.get("mcpRoutes", {}), dict):
            raise ValueError("Configuration and mcpRoutes must be objects.")
        routes = data.setdefault("mcpRoutes", {})
        if action == "add":
            if name in routes and routes[name] != url:
                raise ValueError("Route already exists with a different target; remove it before replacing it.")
            routes[name] = url
        else:
            routes.pop(name, None)
        for route_name, target in routes.items():
            if not isinstance(target, str):
                raise ValueError("mcpRoutes must map names to HTTPS URLs.")
            validate(route_name, target)
        temporary = None
        try:
            with tempfile.NamedTemporaryFile(dir=path.parent, prefix=".mcp-routes-", delete=False) as f:
                temporary = Path(f.name)
                os.chmod(f.name, 0o600)
                f.write((json.dumps(data, indent=2, ensure_ascii=False) + "\n").encode())
            if path.read_bytes() != original:
                raise ValueError("Configuration changed concurrently; retry the command.")
            os.replace(temporary, path)
        finally:
            if temporary is not None:
                temporary.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--config", type=Path, required=True)
    commands = parser.add_subparsers(dest="action", required=True)
    add = commands.add_parser("add")
    add.add_argument("name")
    add.add_argument("url")
    remove = commands.add_parser("remove")
    remove.add_argument("name")
    args = parser.parse_args()
    edit(args.config, args.action, args.name, getattr(args, "url", None))
    if args.action == "add":
        print("http://127.0.0.1:54239/mcp-proxy/" + args.name)
    else:
        print("Removed MCP route: " + args.name)


if __name__ == "__main__":
    os.umask(0o077)
    try:
        main()
    except (OSError, ValueError) as error:
        print("tswork-mcp: " + str(error), file=sys.stderr)
        sys.exit(1)
