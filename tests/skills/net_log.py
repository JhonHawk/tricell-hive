"""What a browser says it did on the network, read from its own record (--log-net-log). Shared by the tests that print."""

import ipaddress
import json
import urllib.parse


REMOTE_CONTACT_EVENTS = ("TCP_CONNECT", "UDP_CONNECT", "UDP_BYTES_SENT", "UDP_BYTES_RECEIVED",
                         "HOST_RESOLVER_MANAGER_JOB", "HTTP_TRANSACTION_READ_RESPONSE_HEADERS",
                         "PROXY_CONFIG_CHANGED")


def read_net_log(path):
    """Chrome's net-log JSON; a log cut after its last complete event line is closed first."""
    text = path.read_text(encoding="utf-8", errors="replace").rstrip()
    try:
        return json.loads(text)
    except ValueError:
        return json.loads(text.rstrip(",") + "]}")


def is_loopback(host):
    host = host.strip("[]")
    if host == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False


def address_host(address):
    """The host of an "ip:port" or "[ipv6]:port" socket address."""
    return address.rsplit(":", 1)[0] if address.count(":") == 1 or address.startswith("[") else address


def missing_net_log_names(log):
    constants = log.get("constants", {})
    missing = [name for name in REMOTE_CONTACT_EVENTS if name not in constants.get("logEventTypes", {})]
    if "QUIC_SESSION" not in constants.get("logSourceType", {}):
        missing.append("QUIC_SESSION")
    missing += [name for name in ("PHASE_BEGIN", "PHASE_END") if name not in constants.get("logEventPhase", {})]
    return missing


def remote_contacts(log):
    """Each completed contact with a non-loopback host the net-log records, as readable lines."""
    constants = log["constants"]
    events = {number: name for name, number in constants["logEventTypes"].items()}
    sources = {number: name for name, number in constants["logSourceType"].items()}
    phases = {number: name for name, number in constants["logEventPhase"].items()}
    contacts, tcp_targets, udp_peers = [], {}, {}
    for event in log["events"]:
        name, phase = events.get(event["type"]), phases.get(event["phase"])
        params, source = event.get("params") or {}, event["source"]["id"]
        if sources.get(event["source"]["type"]) == "QUIC_SESSION":
            contacts.append("QUIC session %s" % params.get("host", "(source %s)" % source))
        elif name == "TCP_CONNECT" and phase == "PHASE_BEGIN":
            tcp_targets[source] = params.get("address_list", [])
        elif name == "TCP_CONNECT" and phase == "PHASE_END" and "net_error" not in params:
            remote = [params["remote_address"]] if "remote_address" in params else tcp_targets.get(source) or ["?"]
            if not all(is_loopback(address_host(address)) for address in remote):
                contacts.append("TCP connection to %s" % ", ".join(remote))
        elif name == "UDP_CONNECT" and "address" in params:
            udp_peers[source] = params["address"]
        elif name in ("UDP_BYTES_SENT", "UDP_BYTES_RECEIVED"):
            peer = udp_peers.get(source, "?")
            if not is_loopback(address_host(peer)):
                contacts.append("UDP datagrams with %s" % peer)
        elif name == "HOST_RESOLVER_MANAGER_JOB" and "host" in params:
            host = urllib.parse.urlsplit(params["host"]).hostname or address_host(params["host"])
            if not is_loopback(host):
                contacts.append("DNS lookup of %s" % host)
        elif name == "HTTP_TRANSACTION_READ_RESPONSE_HEADERS":
            contacts.append("response %s" % (params.get("headers") or ["?"])[0])
    return sorted(set(contacts))


def proxy_configs(log):
    """Each proxy configuration the browser applied; {"from_system": true} is the system's own."""
    names = {number: name for name, number in log["constants"]["logEventTypes"].items()}
    return [(event.get("params") or {}).get("new_config")
            for event in log["events"] if names.get(event["type"]) == "PROXY_CONFIG_CHANGED"]
