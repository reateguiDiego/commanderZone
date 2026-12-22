import concurrent.futures
import json
import os
import queue
import threading
import time
import urllib.parse
import urllib.request

API = os.environ.get("GO_URL", "http://127.0.0.1:8092")
HUB = os.environ.get("MERCURE_URL", "http://127.0.0.1:3000/.well-known/mercure")
PASSWORD = os.environ["USER_PASSWORD"]

def request(path, token=None, data=None, method=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    body = None if data is None else json.dumps(data).encode()
    with urllib.request.urlopen(urllib.request.Request(API + path, data=body, headers=headers, method=method), timeout=20) as res:
        return json.load(res) if res.status != 204 else None

def login(n):
    return request("/auth/login", data={"email": f"test0{n}@test.com", "password": PASSWORD})["token"]

def subscriber(room, ready, events, stop):
    url = HUB + "?" + urllib.parse.urlencode({"topic": "table-assistant/rooms/" + room})
    try:
        with urllib.request.urlopen(url, timeout=20) as stream:
            ready.set()
            while not stop.is_set():
                line = stream.readline()
                if not line:
                    break
                if line.startswith(b"data:"):
                    events.put(json.loads(line[5:]))
    except Exception as error:
        if not stop.is_set():
            events.put(error)

def consume(events, count):
    received = []
    deadline = time.monotonic() + 20
    while len(received) < count:
        event = events.get(timeout=max(0.1, deadline-time.monotonic()))
        if isinstance(event, Exception):
            raise event
        received.append(event)
    return received

def main():
    owner, guest = login(1), login(2)
    room = request("/table-assistant/rooms", owner, {"mode": "single-device", "playerCount": 4})["tableAssistantRoom"]["id"]
    path = "/table-assistant/rooms/" + room
    stop = threading.Event()
    streams = [(threading.Event(), queue.Queue()) for _ in range(2)]
    try:
        for ready, events in streams:
            threading.Thread(target=subscriber, args=(room, ready, events, stop), daemon=True).start()
        assert all(ready.wait(10) for ready, _ in streams), "Mercure subscription failed"
        request(path+"/join", guest, {"deviceId":"phone"})
        # Concurrent distinct actions must arrive in durable order.
        def action(i):
            return request(path+"/actions", owner, {"type":"life.changed","payload":{"playerId":"player-1","delta":1},"clientActionId":f"realtime-{i}"})
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as executor:
            results = list(executor.map(action, range(8)))
        assert all(r["applied"] for r in results)
        assert not action(0)["applied"], "duplicate applied"
        for ready, events in streams:
            received = consume(events, 9)
            # A hub can replay room.created on subscription. Ignore it.
            if received[0]["version"] == 1:
                received = received[1:] + consume(events, 1)
            assert [e["version"] for e in received] == list(range(2, 11)), [e["version"] for e in received]
            assert received[0]["type"] == "participant.joined"
            assert all(e["state"]["version"] == e["version"] for e in received)
            assert len({e["payload"]["clientActionId"] for e in received[1:]}) == 8
            assert received[-1]["state"]["players"][0]["life"] == 48
        final = request(path, guest)["tableAssistantRoom"]
        assert final["version"] == 10 and final["state"]["players"][0]["life"] == 48
        print("PASS: two SSE subscribers; ordered versions 2-10; duplicate suppressed; authoritative snapshot consistent")
    finally:
        stop.set()
        request("/rooms/"+room, owner, method="DELETE")

if __name__ == "__main__":
    main()
