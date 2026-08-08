#!/usr/bin/env python3
"""Validate private work-tailnet JSON and atomically render its PAC."""

import argparse
import json
import os
import re
from pathlib import Path
from typing import Any, NoReturn
from urllib.parse import urlsplit


DOMAIN = re.compile(
    r"^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+"
    r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$"
)
HOSTNAME = re.compile(r"^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$")


def fail(message: str) -> NoReturn:
    raise ValueError(message)


def string_list(config: dict[str, Any], key: str) -> list[str]:
    value = config.get(key, [])
    if not isinstance(value, list) or not all(isinstance(item, str) for item in value):
        fail(f"{key} must be an array of strings")
    return value


def domain(value: str, *, suffix: bool) -> str:
    normalized = value.strip().lower().rstrip(".").lstrip(".")
    if not DOMAIN.fullmatch(normalized):
        fail(f"invalid DNS name: {value!r}")
    return f".{normalized}" if suffix else normalized


def validate_sites(config: dict[str, Any]) -> None:
    sites = config.get("sites", [])
    if not isinstance(sites, list):
        fail("sites must be an array")
    for index, site in enumerate(sites):
        if not isinstance(site, dict):
            fail(f"sites[{index}] must be an object")
        title = site.get("title")
        url = site.get("url")
        if not isinstance(title, str) or not title.strip():
            fail(f"sites[{index}].title must be a non-empty string")
        if not isinstance(url, str):
            fail(f"sites[{index}].url must be a string")
        parsed = urlsplit(url)
        if parsed.scheme not in ("http", "https") or not parsed.hostname:
            fail(f"sites[{index}].url must be an HTTP(S) URL")


def javascript_array(values: list[str]) -> str:
    if not values:
        return "[]"
    entries = ",\n".join(f"    {json.dumps(value)}" for value in values)
    return f"[\n{entries}\n  ]"


def render(proxy: str, suffixes: list[str], hosts: list[str]) -> str:
    return f"""// Generated from private work-tailnet configuration. Do not edit.

function FindProxyForURL(url, host) {{
  var WORK = {json.dumps(f"PROXY {proxy}")};
  var workSuffixes = {javascript_array(suffixes)};
  var workHosts = {javascript_array(hosts)};

  host = host.toLowerCase();
  if (host.charAt(host.length - 1) == ".") host = host.slice(0, -1);

  for (var i = 0; i < workSuffixes.length; i++) {{
    if (dnsDomainIs(host, workSuffixes[i])) return WORK;
  }}
  for (var j = 0; j < workHosts.length; j++) {{
    if (host == workHosts[j]) return WORK;
  }}
  return "DIRECT";
}}
"""


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--config", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--proxy", required=True)
    args = parser.parse_args()

    config = json.loads(args.config.read_text(encoding="utf-8"))
    if not isinstance(config, dict):
        fail("configuration root must be an object")

    hostname = config.get("hostname")
    if not isinstance(hostname, str) or not HOSTNAME.fullmatch(hostname):
        fail("hostname must be a non-empty DNS label")

    suffixes = list(dict.fromkeys(domain(value, suffix=True) for value in string_list(config, "magicDnsSuffixes")))
    hosts = list(dict.fromkeys(domain(value, suffix=False) for value in string_list(config, "proxyHosts")))
    if not suffixes and not hosts:
        fail("configure at least one magicDnsSuffixes or proxyHosts entry")
    validate_sites(config)

    args.output.parent.mkdir(parents=True, exist_ok=True)
    temporary = args.output.with_name(f"{args.output.name}.tmp")
    temporary.write_text(render(args.proxy, suffixes, hosts), encoding="utf-8")
    os.chmod(temporary, 0o600)
    os.replace(temporary, args.output)
    print(hostname)


if __name__ == "__main__":
    main()
