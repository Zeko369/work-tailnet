#!/usr/bin/env python3
"""Serve one generated PAC on localhost with the correct content type and no caching."""

import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit


ADDRESS = ("127.0.0.1", 1057)


class Handler(BaseHTTPRequestHandler):
    pac: Path

    def _send_pac_headers(self, content_length: int) -> None:
        self.send_response(200)
        self.send_header("Content-Type", "application/x-ns-proxy-autoconfig")
        self.send_header("Cache-Control", "no-store, max-age=0")
        self.send_header("Content-Length", str(content_length))
        self.end_headers()

    def do_HEAD(self) -> None:
        if urlsplit(self.path).path not in ("/proxy.pac", "/wpad.dat"):
            self.send_error(404)
            return

        self._send_pac_headers(self.pac.stat().st_size)

    def do_GET(self) -> None:
        if urlsplit(self.path).path not in ("/proxy.pac", "/wpad.dat"):
            self.send_error(404)
            return

        content = self.pac.read_bytes()
        self._send_pac_headers(len(content))
        self.wfile.write(content)

    def log_message(self, format: str, *args: object) -> None:
        return


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("pac", type=Path)
    args = parser.parse_args()
    pac = args.pac.resolve(strict=True)
    Handler.pac = pac
    ThreadingHTTPServer(ADDRESS, Handler).serve_forever()


if __name__ == "__main__":
    main()
