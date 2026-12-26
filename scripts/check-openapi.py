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

print("OpenAPI and published examples validated")
