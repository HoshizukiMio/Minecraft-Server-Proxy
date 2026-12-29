"""Local integration test: python tests/management_e2e.py /path/to/Minecraft-Server-Proxy"""
import http.client
import bedrock
import json
import os
from pathlib import Path
import secrets
import socket
import struct
import subprocess
import sys
import tempfile
import time

HOST = "127.0.0.1"
BINARY = str(Path(sys.argv[1]).resolve())
PASSWORD = secrets.token_hex(24)


def listener():
    s = socket.socket()
    s.bind((HOST, 0))
    s.settimeout(4)
    s.listen()
    return s


def packet(b):
    assert len(b) < 128
    return bytes([len(b)]) + b


def exact(sock, n):
    data = b""
    while len(data) < n:
        part = sock.recv(n - len(data))
        assert part, "early EOF"
        data += part
    return data


def varint(sock):
    size = 0
    for shift in range(0, 35, 7):
        b = exact(sock, 1)[0]
        size |= (b & 127) << shift
        if b < 128:
            return size
    raise ValueError("bad varint")


def handshake(host, port, intent=2):
    return packet(b"\x00\xfc\x05" + packet(host.encode()) + struct.pack(">HB", port, intent))


def login(port, name="Alice", host="test.invalid"):
    s = socket.create_connection((HOST, port), timeout=4)
    s.sendall(handshake(host, port) + packet(b"\x00" + packet(name.encode()) + bytes(range(16))))
    return s


def run():
    with tempfile.TemporaryDirectory() as tmp, listener() as upstream, listener() as spare, listener() as admin:
        proxy_port, api_port = spare.getsockname()[1], admin.getsockname()[1]
        target_port = upstream.getsockname()[1]
        admin.close()
        spare.close()
        service = dict(Name="entry", Listen=proxy_port)
        target = dict(TargetAddress=HOST, TargetPort=target_port, Minecraft=dict(IgnoreSRVRedirect=True))
        cfg = dict(Services=[service], Outbounds=[dict(Name="out", **target)],
                   Router=dict(Rules=[dict(Type="always", Sniff=["minecraft"], Outbound="out")],
                               DefaultOutbound="RESET"))
        Path(tmp, "Minecraft-Server-Proxy.json").write_text(json.dumps(cfg))
        env = dict(os.environ, MSP_ADMIN_PASSWORD=PASSWORD, MSP_ADMIN_LISTEN=f"{HOST}:{api_port}",
                   MSP_ADMIN_STATE="state.json")
        token = ""

        def api(op, body=None, status=200):
            c = http.client.HTTPConnection(HOST, api_port, timeout=3)
            try:
                c.request("GET" if body is None else "POST", "/api/" + op,
                          None if body is None else json.dumps(body),
                          {"Authorize": token, "Content-Type": "application/json"})
                r = c.getresponse()
                data = json.loads(r.read())
                assert r.status == data["status"] == status, (op, r.status, data)
                return data
            finally:
                c.close()

        def start():
            proc = subprocess.Popen([BINARY], cwd=tmp, env=env, stdout=subprocess.DEVNULL)
            try:
                for _ in range(80):
                    if proc.poll() is not None:
                        raise RuntimeError("server exited")
                    try:
                        api("get_online_users", status=401)
                        return proc
                    except OSError:
                        time.sleep(.05)
                raise TimeoutError("server startup")
            except BaseException:
                proc.kill()
                proc.wait()
                raise

        def denied(name):
            with login(proxy_port, name) as client:
                msg = exact(client, varint(client))
                assert msg[0] == 0 and (b"denied" in msg or b"full" in msg), msg

        def status():
            with socket.create_connection((HOST, proxy_port), timeout=4) as s:
                s.sendall(handshake("test.invalid", proxy_port, 1) + b"\x01\x00")
                varint(s)
                assert exact(s, 1) == b"\x00"
                return json.loads(exact(s, varint(s)))

        proc = start()
        try:
            api("login", {"password": "invalid"}, 401)
            token = api("login", {"password": PASSWORD})["token"]
            api("set_motd", {"motd": {"description": {"text": "test"}}})
            assert status()["description"]["text"] == "test"
            assert not api("get_online_users")["online_users"]
            api("set_motd", {"motd": None})
            api("enable_whitelist")
            denied("Alice")
            api("add_whitelist_user", {"username": "ALICE"})
            api("add_blacklist_user", {"username": "alice"})
            denied("Alice")
            api("remove_blacklist_user", {"username": "alice"})
            api("set_max_users", {"max_users": 1})
            with listener() as other:
                port = other.getsockname()[1]
                api("set_user_proxy", dict(username="Alice", proxy_address=HOST, proxy_port=port))
                with login(proxy_port) as local, other.accept()[0] as remote:
                    remote.settimeout(4)
                    first = handshake(HOST, port) + packet(b"\x00\x05Alice" + bytes(range(16)))
                    assert exact(remote, len(first)) == first
                    denied("Alice")
                    up, down = os.urandom(35000), os.urandom(17000)
                    local.sendall(up)
                    assert exact(remote, len(up)) == up
                    remote.sendall(down)
                    assert exact(local, len(down)) == down
                    row, = api("get_online_users")["online_users"]
                    assert row["username"] == "Alice" and row["uuid"] == "00010203-0405-0607-0809-0a0b0c0d0e0f"
                    assert row["proxy_target"] == f"{HOST}:{port}"
                    expected = dict(upload_bytes=len(up)+len(first), download_bytes=len(down))
                    assert row["current_proxy_flow"] == row["total_proxy_flow"] == sum(expected.values())
                    assert api("get_traffic")["players"]["alice"] == expected
                    api("kick_player", dict(session_id=row["session_id"]))
                    assert local.recv(1) == remote.recv(1) == b""
            for _ in range(40):
                if not api("get_online_users")["online_users"]:
                    break
                time.sleep(.025)
            assert api("get_online_users")["online_users"] == []
            api("remove_user_proxy", dict(username="Alice"))
            assert api("get_online_number_list", dict(granularity="minute"))["user_numbers"]
            assert api("get_logs")["logs"]
            api("logout")
            api("get_traffic", status=401)
        finally:
            proc.terminate()
            proc.wait(timeout=6)
        proc = start()
        try:
            token = api("login", {"password": PASSWORD})["token"]
            assert api("get_traffic")["players"]["alice"] == expected
            assert api("get_whitelist")["whitelist_status"]
            assert api("get_online_users")["max_users"] == 1
            denied("Bob")
            with login(proxy_port) as local, upstream.accept()[0] as remote:
                remote.settimeout(4)
                assert remote.recv(1)
                api("kick_player", dict(username="Alice"))
                assert local.recv(1) == b""
        finally:
            proc.terminate()
            proc.wait(timeout=6)
        print("PASS router")

        cfg["Outbounds"] = [dict(Name="out", Minecraft=dict(ManagedDomain="mc.example.org"))]
        Path(tmp, "Minecraft-Server-Proxy.json").write_text(json.dumps(cfg))
        server = dict(name="Test", subdomain="test", address=HOST, port=target_port, enabled=True, srv=False)
        host = "test.mc.example.org"

        def rejected(domain):
            with socket.create_connection((HOST, proxy_port), timeout=3) as client:
                try:
                    client.sendall(handshake(domain, proxy_port, 1) + b"\x01\x00")
                    assert client.recv(1) == b""
                except (ConnectionResetError, ConnectionAbortedError):
                    pass

        proc = start()
        try:
            api("add_server", dict(server=server), 401)
            token = api("login", {"password": PASSWORD})["token"]
            rejected(host)
            api("add_server", dict(server=server))
            api("add_server", dict(server=server), 409)
            rejected("test.mc.example.org.evil")
            with socket.create_connection((HOST, proxy_port), timeout=4) as client:
                client.sendall(handshake(host.upper()+".", proxy_port, 1) + b"\x01\x00")
                with upstream.accept()[0] as remote:
                    remote.settimeout(4)
                    first = handshake(HOST, target_port, 1) + b"\x01\x00"
                    assert exact(remote, len(first)) == first
            with listener() as other:
                port = other.getsockname()[1]
                api("update_server", dict(original="test", server=dict(server, port=port)))
                with login(proxy_port, host=host) as local, other.accept()[0] as remote:
                    remote.settimeout(4)
                    first = handshake(HOST, port) + packet(b"\x00\x05Alice" + bytes(range(16)))
                    assert exact(remote, len(first)) == first
                    api("update_server", dict(original="test", server=dict(server, enabled=False)))
                    rejected(host)
                    local.sendall(b"still online")
                    assert exact(remote, 12) == b"still online"
            api("update_server", dict(original="test", server=dict(server, subdomain="new")))
            rejected(host)
        finally:
            proc.terminate()
            proc.wait(timeout=6)
        proc = start()
        try:
            token = api("login", {"password": PASSWORD})["token"]
            assert api("get_servers")["servers"] == [dict(server, subdomain="new")]
            with login(proxy_port, host="new.mc.example.org") as local, upstream.accept()[0] as remote:
                remote.settimeout(4)
                assert remote.recv(1)
            api("remove_server", dict(original="new"))
            rejected("new.mc.example.org")
            pe, traffic = bedrock.exercise(api, rejected)
        finally:
            proc.terminate()
            proc.wait(timeout=6)
        proc = start()
        try:
            token = api("login", {"password": PASSWORD})["token"]
            bedrock.restored(api, pe, traffic)
        finally:
            proc.terminate()
            proc.wait(timeout=6)
        print("PASS managed servers")


if __name__ == "__main__":
    run()
