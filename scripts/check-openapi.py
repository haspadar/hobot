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
for endpoint in ("/fetch", "/extract"):
    operation = document["paths"][endpoint]["post"]
    request = operation["requestBody"]["content"]["application/json"]
    requests[endpoint] = validator(request)
    check_examples(request)
    for response in operation["responses"].values():
        check_examples(response["content"]["application/json"])

for path in Path("examples").glob("*/*request.json"):
    endpoint = "/extract" if path.name == "extract-request.json" else "/fetch"
    requests[endpoint].validate(json.loads(path.read_bytes()))

print("OpenAPI and published examples validated")
