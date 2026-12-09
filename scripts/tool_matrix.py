#!/usr/bin/env python3
"""Print the GDG tool annotation matrix."""
import json
import urllib.request

URL = "http://127.0.0.1:8770/mcp"


def rpc(method, params, req_id):
    body = {"jsonrpc": "2.0", "id": req_id, "method": method, "params": params}
    req = urllib.request.Request(
        URL,
        data=json.dumps(body).encode(),
        headers={
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.loads(resp.read().decode())


rpc("initialize", {
    "protocolVersion": "2025-06-18",
    "capabilities": {},
    "clientInfo": {"name": "matrix", "version": "0"},
}, 1)
tools = rpc("tools/list", {}, 2)["result"]["tools"]

header = "%-26s %-12s %-9s %-10s" % ("tool", "destructive", "readOnly", "openWorld")
print(header)
print("-" * len(header))
for t in sorted(tools, key=lambda x: x["name"]):
    a = t.get("annotations", {})
    print("%-26s %-12s %-9s %-10s" % (
        t["name"],
        a.get("destructiveHint"),
        a.get("readOnlyHint"),
        a.get("openWorldHint"),
    ))
print("\ntotal: %d tools" % len(tools))
