# Runs a Tinkpad pad: python run.py <pad> <mark> <project folder> <kind>
import ast
import inspect
import json
import linecache
import os
import sys
import time
import traceback
import types

_pad, _mark, _root, _kind = sys.argv[1:5]
_out = sys.stdout
_dumps = json.dumps


def _send(report):
    _out.write("\x1eTP" + _mark + _dumps(report, ensure_ascii=True, default=str) + "\n")
    _out.flush()


# ---------- values ----------

_DEEP, _WIDE, _LONG = 6, 100, 20000


class _Describer:
    def __init__(self):
        self.left = 5000  # nodes in one value, whatever its shape

    def text(self, v, k):
        s = v if isinstance(v, str) else str(v)
        node = {"k": k, "v": s[:_LONG]}
        if len(s) > _LONG:
            node["m"] = True
        return node

    def items(self, node, pairs, size, deep, above):
        node["n"] = size
        node["i"] = got = []
        if deep >= _DEEP:
            if size:
                node["m"] = True
            return node
        for key, value in pairs:
            if len(got) >= _WIDE or self.left <= 0:
                node["m"] = True
                break
            got.append([key, self.node(value, deep + 1, above)])
        return node

    def node(self, v, deep=0, above=()):
        self.left -= 1
        if v is None:
            return {"k": "nil", "v": "None"}
        t = type(v)
        if t is bool:
            return {"k": "bool", "v": str(v)}
        if t in (int, float, complex):
            try:
                return self.text(repr(v), "num")
            except ValueError:  # an int with more digits than Python will write
                return {"k": "num", "v": hex(v)[:_LONG]}
        if t is str:
            return self.text(v, "str")
        name = t.__name__
        if id(v) in above:
            return {"k": "cut", "v": "the same " + name + " again"}
        above = above + (id(v),)
        try:
            if t in (list, tuple, set, frozenset):
                node = {"k": "list"}
                if t is not list:
                    node["c"] = name
                return self.items(node, ((i, x) for i, x in enumerate(v)), len(v), deep, above)
            if isinstance(v, dict):
                node = {"k": "map"}
                if t is not dict:
                    node["c"] = name
                return self.items(node, ((k if isinstance(k, str) else repr(k), x) for k, x in v.items()), len(v), deep, above)
            special = self.django(v, deep, above) or self.pandas(v, deep, above)
            if special:
                return special
            if isinstance(v, BaseException):
                return self.text(name + ": " + str(v), "obj")
            if hasattr(v, "__dataclass_fields__") and not isinstance(v, type):
                fields = [(f, getattr(v, f, None)) for f in v.__dataclass_fields__]
                return self.items({"k": "obj", "c": name}, fields, len(fields), deep, above)
            if isinstance(v, tuple) and hasattr(v, "_fields"):
                return self.items({"k": "obj", "c": name}, zip(v._fields, v), len(v), deep, above)
            node = self.text(repr(v), "obj")
            if t.__repr__ is object.__repr__ and getattr(v, "__dict__", None):
                fields = [(k, x) for k, x in vars(v).items() if not k.startswith("__")]
                return self.items({"k": "obj", "c": name}, fields, len(fields), deep, above)
            return node
        except Exception as e:  # its own code failed, in __repr__ or a query
            return {"k": "obj", "c": name, "v": "can't be shown: " + type(e).__name__ + ": " + str(e)[:500]}

    def django(self, v, deep, above):
        if "django.db.models" not in sys.modules:
            return None
        from django.db import models

        if isinstance(v, models.Model):
            late = v.get_deferred_fields()
            fields = [(f.attname, getattr(v, f.attname)) for f in v._meta.concrete_fields if f.attname not in late]
            return self.items({"k": "obj", "c": type(v).__name__}, fields, len(fields), deep, above)
        if isinstance(v, models.QuerySet):
            some = list(v[: _WIDE + 1]) if v._result_cache is None and not v.query.is_sliced else list(v)
            node = self.items({"k": "list", "c": "QuerySet"}, enumerate(some), len(some), deep, above)
            if len(some) > _WIDE:
                node["n"] = v.count()
            return node
        return None

    def pandas(self, v, deep, above):
        pd = sys.modules.get("pandas")
        if pd is None:
            return None
        if isinstance(v, getattr(pd, "DataFrame", ())):
            rows = v.head(_WIDE).to_dict("records")
            node = self.items({"k": "list", "c": "DataFrame"}, enumerate(rows), len(v), deep, above)
            if len(v) > len(rows):
                node["m"] = True
            return node
        return None


def _value(v, label=None):
    report = {"t": "value", "value": _Describer().node(v)}
    if label:
        report["label"] = label
    _send(report)


# ---------- errors ----------


def _error(e):
    frames = []
    for f in traceback.extract_tb(e.__traceback__):
        if f.filename == __file__ or f.filename.startswith("<frozen "):
            continue
        mine = f.filename == "pad.py"
        frames.append({"file": f.filename, "line": f.lineno, "fn": "" if f.name == "<module>" else f.name, "pad": mine})
    if isinstance(e, SyntaxError) and e.filename == "pad.py":
        frames = [{"file": "pad.py", "line": e.lineno, "col": e.offset, "pad": True}]
    frames.reverse()
    message = e.msg if isinstance(e, SyntaxError) else str(e)
    report = {"t": "error", "type": type(e).__name__, "message": str(message)[:_LONG], "trace": frames[:60]}
    cause = e.__cause__ or (None if e.__suppress_context__ else e.__context__)
    if cause is not None and not isinstance(e, SyntaxError):
        report["cause"] = type(cause).__name__ + ": " + str(cause)[:2000]
    _send(report)


# ---------- projects ----------


def _django(space):
    import re

    with open(os.path.join(_root, "manage.py"), encoding="utf-8") as f:
        m = re.search(r"DJANGO_SETTINGS_MODULE['\"]\s*(?:,|\]\s*=)\s*['\"]([\w.]+)['\"]", f.read())
    if m:
        os.environ.setdefault("DJANGO_SETTINGS_MODULE", m.group(1))
    import django

    django.setup()
    from django.apps import apps
    from django.db import connections

    def log(execute, sql, params, many, context):
        began = time.perf_counter()
        try:
            return execute(sql, params, many, context)
        finally:
            _send({
                "t": "query", "sql": str(sql)[:_LONG], "on": context["connection"].alias,
                "with": [] if params is None else [str(p)[:500] for p in (params.values() if isinstance(params, dict) else params)][:200],
                "ms": round((time.perf_counter() - began) * 1000, 2),
            })

    for connection in connections.all():
        connection.execute_wrappers.append(log)
    for model in apps.get_models():
        space.setdefault(model.__name__, model)


def _main():
    with open(_pad, encoding="utf-8") as f:
        code = f.read()
    linecache.cache["pad.py"] = (len(code), None, [line + "\n" for line in code.split("\n")], "pad.py")
    me = types.ModuleType("__main__")
    me.__dict__["__file__"] = os.path.join(_root or os.getcwd(), "pad.py")
    sys.modules["__main__"] = me
    sys.argv = ["pad.py"]
    sys.path[0] = _root or os.getcwd()
    space = me.__dict__
    try:
        tree = ast.parse(code, "pad.py")
        last = None
        if tree.body and isinstance(tree.body[-1], ast.Expr):
            last = ast.Expression(tree.body.pop().value)
        flags = ast.PyCF_ALLOW_TOP_LEVEL_AWAIT
        # inherit nothing from this file, whatever it says at the top
        body = compile(tree, "pad.py", "exec", flags, dont_inherit=True)
        future = body.co_flags & 0x1FE0000  # `from __future__ import …` counts for the last line too
        tail = compile(last, "pad.py", "eval", flags | future, dont_inherit=True) if last else None
        if _kind == "django":
            _django(space)
        waits = [c is not None and bool(c.co_flags & inspect.CO_COROUTINE) for c in (body, tail)]
        label = None
        if any(waits):
            import asyncio

            async def run():
                got = eval(body, space)
                if waits[0]:
                    await got
                got = eval(tail, space) if tail else None
                return await got if waits[1] else got

            result = asyncio.run(run())
        else:
            exec(body, space)
            result = eval(tail, space) if tail else None
        if inspect.iscoroutine(result):
            import asyncio

            result, label = asyncio.run(result), "awaited"
        if last:
            _value(result, label)
    except SystemExit:
        raise
    except BaseException as e:
        _error(e)
        sys.stdout.flush()
        sys.exit(1)


_main()
