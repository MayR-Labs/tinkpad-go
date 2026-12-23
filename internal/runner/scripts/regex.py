# Tries a pattern for Tinkpad's regex playground: JSON in, JSON out. Places
# are in bytes.
import json
import re
import sys
import time
import warnings

warnings.simplefilter("ignore")
given = json.loads(sys.stdin.buffer.read().decode("utf-8"))
text = given["text"]
out = {"matches": [], "more": False, "error": "", "ms": 0}
flags = 0
for f in given["flags"]:
    flags |= {"i": re.I, "m": re.M, "s": re.S, "x": re.X, "a": re.A}[f]

try:
    pattern = re.compile(given["pattern"], flags)
    began = time.perf_counter()
    found = []
    for m in pattern.finditer(text):
        if len(found) == 1000:
            out["more"] = True
            break
        found.append(m)
    out["ms"] = round((time.perf_counter() - began) * 1000, 3)

    names = {i: name for name, i in pattern.groupindex.items()}
    places = sorted({p for m in found for i in range(pattern.groups + 1) for p in m.span(i) if p >= 0})
    at, last, size = {-1: -1}, 0, 0
    for p in places:
        size += len(text[last:p].encode("utf-8", "surrogatepass"))
        at[p], last = size, p
    for m in found:
        out["matches"].append(
            [{"name": names.get(i, ""), "from": at[m.start(i)], "to": at[m.end(i)]} for i in range(pattern.groups + 1)]
        )
    if given["replace"] is not None:
        out["replaced"] = pattern.sub(given["replace"], text)
except (re.error, IndexError, OverflowError, RecursionError, ValueError) as e:
    out["error"] = str(e) or type(e).__name__

sys.stdout.write("\x1eTP" + json.dumps(out))
