#!/usr/bin/env python3
"""Minimal MCP streamable-HTTP client for smoke-testing GDG.

Usage:
  ./scripts/mcp_call.py <tool_name> '<json_args>'
  ./scripts/mcp_call.py --list
"""
import json
import sys
import urllib.request

URL = "http://127.0.0.1:8770/mcp"


def rpc(method, params=None, req_id=1):
    body = {"jsonrpc": "2.0", "id": req_id, "method": method}
    if params is not None:
        body["params"] = params
    req = urllib.request.Request(
        URL,
        data=json.dumps(body).encode(),
        headers={
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=120) as resp:
        raw = resp.read().decode()
    # Server runs with JSONResponse=true, but tolerate SSE framing anyway.
    if raw.startswith("event:") or raw.startswith("data:"):
        for line in raw.splitlines():
            if line.startswith("data:"):
                raw = line[5:].strip()
                break
    return json.loads(raw)


def main():
    rpc("initialize", {
        "protocolVersion": "2025-06-18",
        "capabilities": {},
        "clientInfo": {"name": "gdg-smoke", "version": "0"},
    })
    if sys.argv[1] == "--list":
        out = rpc("tools/list", {}, 2)
        for t in out["result"]["tools"]:
            print(t["name"], "|", t.get("annotations", {}).get("title"))
        return
    tool = sys.argv[1]
    args = json.loads(sys.argv[2]) if len(sys.argv) > 2 else {}
    out = rpc("tools/call", {"name": tool, "arguments": args}, 3)
    print(json.dumps(out, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
