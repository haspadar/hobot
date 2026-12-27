"""Validate the OpenAPI contract and published request and response examples."""

import json
from pathlib import Path

from jsonschema import Draft202012Validator
from openapi_spec_validator import validate

document = json.loads(Path("openapi.yaml").read_bytes())
validate(document)


def validator(media):
    return Draft202012Validator(dict(media["schema"], components=document["components"]))


def check_examples(media):
    schema = validator(media)
    for example in media.get("examples", {}).values():
        schema.validate(example["value"])
    if "example" in media:
        schema.validate(media["example"])


requests = {}
for endpoint in ("/fetch", "/extract", "/discover"):
    operation = document["paths"][endpoint]["post"]
    request = operation["requestBody"]["content"]["application/json"]
    requests[endpoint] = validator(request)
    check_examples(request)
    for response in operation["responses"].values():
        check_examples(response["content"]["application/json"])

for path in Path("examples").glob("*/*request.json"):
    endpoint = {"extract-request.json": "/extract", "discover-request.json": "/discover"}.get(path.name, "/fetch")
    requests[endpoint].validate(json.loads(path.read_bytes()))

# Per-operation browser mode must remain replayable without changing service defaults.
base = {"request": {"url": "https://example.com/"}}
for mode in ("headless", "headed"):
    requests["/fetch"].validate(dict(base, mode="browser", browser_mode=mode))
requests["/fetch"].validate(dict(base, mode="browser"))
requests["/fetch"].validate(base)
assert not requests["/fetch"].is_valid(dict(base, mode=None, browser_mode="headed"))
for value in (None, "", "Headed", "auto", True, 1, [], {}):
    assert not requests["/fetch"].is_valid(dict(base, mode="browser", browser_mode=value)), value
for mode in (None, "", "plain"):
    for browser_mode in ("headless", "headed"):
        operation = dict(base, browser_mode=browser_mode)
        if mode is not None:
            operation["mode"] = mode
        assert not requests["/fetch"].is_valid(operation), operation

# Fetch selectors must agree with runtime exclusivity and safe-read validation.
for selection in ({"proxies": ["east", "west"]}, {"discover": True},
                  {"discover": {}}, {"discover": {"ttl": "6h", "contains": "pear", "matches": "^pear"}},
                  {"proxy": "", "discover": False}):
    requests["/fetch"].validate(dict(base, **selection))
for selection in ({"proxies": None}, {"proxies": []}, {"proxies": [""]},
                  {"proxies": ["east", "east"]}, {"proxies": "east"},
                  {"proxy": "", "proxies": ["east"]}, {"proxy": "", "discover": True},
                  {"proxies": ["east"], "discover": {}}, {"discover": None},
                  {"discover": {"contains": ""}}, {"discover": {"matches": None}},
                  {"discover": {"unknown": True}}, {"discover": True, "mode": "browser"}):
    assert not requests["/fetch"].is_valid(dict(base, **selection)), selection
for request in ({"url": "https://example.invalid/", "method": "POST"},
                {"url": "https://example.invalid/", "body": None}):
    assert not requests["/fetch"].is_valid({"discover": True, "request": request}), request

# Scalar HTML selection types must agree with runtime validation on both routes.
for endpoint in ("/extract", "/fetch"):
    envelope = {"html": ""} if endpoint == "/extract" else base

    def html_operation(schema):
        return dict(envelope, results={"value": {"type": "html_value", "schema": schema}})

    for schema in ({"selector": "img", "type": "count"},
                   {"xpath": 'self::*[contains(@class,"corner-premium")]', "type": "exists"},
                   {"selector": "a", "type": "query_param", "attribute": "href", "param": "id", "all": True}):
        requests[endpoint].validate(html_operation(schema))
    for schema in ({"type": "count", "all": True}, {"type": "exists", "attribute": "href"},
                   {"type": "query_param", "param": "id"},
                   {"type": "query_param", "attribute": "href", "param": ""},
                   {"type": "text", "param": "id"},
                   {"type": "count", "pattern": "x"},
                   {"type": "query_param", "attribute": "href", "param": "id", "pattern": "x"}):
        assert not requests[endpoint].is_valid(html_operation(schema)), (endpoint, schema)

# XPath exclusions retain runtime type restrictions and nonempty exclusivity.
for endpoint, operation in (("/extract", {"html": "<p>A</p>"}), ("/fetch", base)):
    def with_schema(schema):
        return dict(operation, results={"v": {"type": "html_value", "schema": schema}})

    for schema in ({"exclude_xpath": ".//p"},
                   {"type": "text", "exclude_xpath": ".//p"},
                   {"type": "spaced_text", "exclude_xpath": ".//p"},
                   {"exclude": "i", "exclude_xpath": ""},
                   {"exclude": "", "exclude_xpath": ".//p"}):
        requests[endpoint].validate(with_schema(schema))
    for schema in ({"exclude": "i", "exclude_xpath": ".//p"},
                   {"type": "inner_html", "exclude_xpath": ".//p"},
                   {"type": "attr", "attribute": "href", "exclude_xpath": ".//p"},
                   {"type": "int", "exclude_xpath": ".//p"},
                   {"exclude_xpath": "p" * 1025}):
        assert not requests[endpoint].is_valid(with_schema(schema)), schema

# Literal string mode is exclusive, bounded and unavailable on fetched results.
groups = {"parts": {"type": "regex_groups", "pattern": "(a)"}}
for texts in ([], ["a", "other"], [""]):
    requests["/extract"].validate({"texts": texts, "results": groups})
for extra in ({"html": ""}, {"html_max_nodes": 1}, {"unknown": True}):
    assert not requests["/extract"].is_valid(dict(texts=[], results=groups, **extra)), extra
for texts in (None, "a", [None], [1], [{}], [""] * 10001):
    assert not requests["/extract"].is_valid({"texts": texts, "results": groups}), texts
for selection in ({"type": "regex_groups"}, {"type": "regex_groups", "pattern": ""},
                  {"type": "regex_groups", "pattern": "x" * 1025},
                  dict(groups["parts"], schema={}), dict(groups["parts"], schema=None),
                  dict(groups["parts"], selector=""), dict(groups["parts"], optional=False),
                  {"type": "html_value", "schema": {}}):
    assert not requests["/extract"].is_valid({"texts": [], "results": {"x": selection}}), selection
assert not requests["/fetch"].is_valid(dict(base, results=groups))
assert not requests["/extract"].is_valid({"html": "", "results": groups})

print("OpenAPI and published examples validated")
