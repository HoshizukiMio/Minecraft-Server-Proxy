"""UDP integration checks. Run via tests/management_e2e.py."""
import socket
import struct
from contextlib import closing

HOST = "127.0.0.1"
MAGIC = bytes.fromhex("00ffff00fefefefefdfdfdfd12345678")
PING = b"\x01" + bytes(8) + MAGIC + bytes(8)
OPEN = b"\x05" + MAGIC + b"\x0b" + bytes(1400)
REPLY = b"\x08" + MAGIC + bytes(30)


def udp():
    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    sock.settimeout(3)
    sock.bind((HOST, 0))
    return sock


def pong(port):
    motd = f"MCPE;Local;800;1.21;1;8;22;World;Survival;1;{port};{port};".encode()
    return b"\x1c" + bytes(16) + MAGIC + struct.pack(">H", len(motd)) + motd


def exercise(api, rejected):
    with udp() as upstream, udp() as busy, udp() as temp, udp() as first, udp() as second:
        port = temp.getsockname()[1]
        dest = (HOST, port)
        server = dict(name="Test Bedrock", subdomain="pe", edition="bedrock", listen_port=port,
                      address=HOST, port=upstream.getsockname()[1], enabled=True, srv=False)
        for invalid in [dict(listen_port=0), dict(edition="unknown"), dict(srv=True), dict(listen_port=53)]:
            api("add_server", dict(server={**server, **invalid}), 400)
        api("add_server", dict(server=dict(server, listen_port=busy.getsockname()[1])), 409)
        assert not api("get_servers")["servers"]
        temp.close()
        api("add_server", dict(server=server))
        api("add_server", dict(server=dict(server, subdomain="second")), 409)
        rejected("pe.mc.example.org")
        api("update_server", dict(original="pe", server=dict(server, listen_port=busy.getsockname()[1])), 409)
        assert api("get_servers")["servers"] == [server]
        first.sendto(b"invalid", dest)
        first.sendto(PING, dest)
        data, src = upstream.recvfrom(2048)
        assert data == PING
        upstream.sendto(pong(1234), src)
        assert first.recvfrom(2048) == (pong(port), dest)
        assert api("get_servers")["bedrock_sessions"]["pe.mc.example.org"] == 0
        addresses = []
        for c in (first, second):
            c.sendto(OPEN, dest)
            data, source = upstream.recvfrom(2048)
            assert data == OPEN and source not in addresses
            addresses.append(source)
            upstream.sendto(REPLY, source)
            assert c.recvfrom(2048) == (REPLY, dest)
        assert addresses[0] == src
        assert api("get_servers")["bedrock_sessions"]["pe.mc.example.org"] == 2
        for i, c in enumerate((first, second)):
            packet = b"\x84" + bytes([i])*1200
            c.sendto(packet, dest)
            assert upstream.recvfrom(2048) == (packet, addresses[i])
            upstream.sendto(packet[::-1], addresses[i])
            assert c.recvfrom(2048) == (packet[::-1], dest)
        traffic = api("get_traffic")["bedrock"]["pe.mc.example.org"]
        assert traffic == dict(upload_bytes=len(PING) + 2*(len(OPEN)+1201),
                               download_bytes=len(pong(port)) + 2*(len(REPLY)+1201))
        updated = dict(server, port=busy.getsockname()[1])
        api("update_server", dict(original="pe", server=updated))
        first.sendto(PING, dest)
        assert busy.recvfrom(2048)[0] == PING
        api("update_server", dict(original="pe", server=dict(server, enabled=False)))
        with closing(socket.socket(socket.AF_INET, socket.SOCK_DGRAM)) as released:
            released.bind(dest)
        api("update_server", dict(original="pe", server=server))
        return server, api("get_traffic")["bedrock"]


def restored(api, server, traffic):
    assert api("get_traffic")["bedrock"] == traffic
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as fake, udp() as c:
        fake.bind((HOST, server["port"]))
        fake.settimeout(3)
        c.sendto(PING, (HOST, server["listen_port"]))
        assert fake.recvfrom(2048)[0] == PING
        api("remove_server", dict(original="pe"))
        assert not api("get_servers")["servers"]
    print("PASS Bedrock discovery, isolated clients, UDP rebinding, byte counts and restart")
